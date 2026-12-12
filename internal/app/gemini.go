package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"strings"
)

// maxScenes caps one project. Above it a single render would monopolize the
// one-worker queue for hours and fill the disk with clips; the user splits
// the script instead.
const maxScenes = 500

// planScenes is the brain: Gemini reads the script and returns scenes with
// English stock-footage keywords. Without a key or with Gemini off, each
// non-empty line becomes a scene with keywords extracted locally.
func planScenes(st *Store, p *Project) error {
	s := st.effective(p)
	if !s.UseGemini || len(keyPool(s.GeminiAPIKey)) == 0 {
		st.update(p, func() { p.addLog("Gemini off or no key: splitting the script into sentences") })
		return planByLines(p, s.UseDirector)
	}

	prompt := `You are a video director. Split this script into scenes for a short video.
For each scene return:
- "text": the exact narration sentence(s) from the script, unchanged, in the original language
- "keywords": 2-4 English search keywords for stock footage that visually fits the scene
Return JSON only: {"scenes":[{"text":"...","keywords":"..."}]}
Aim for 4-10 scenes. Script:

` + p.Script
	if s.UseDirector {
		prompt = directorPrompt(p.Script)
	}

	if openAIConfigured(s) {
		text, err := openAIText(s, prompt)
		if err == nil && applyScenePlan(st, p, text, "script provider") {
			return nil
		}
		st.update(p, func() { p.addLog("script provider failed (%v), falling back", err) })
		if !s.UseGemini || len(keyPool(s.GeminiAPIKey)) == 0 {
			return planByLines(p, s.UseDirector)
		}
	}

	body, _ := json.Marshal(map[string]interface{}{
		"contents":         []map[string]interface{}{{"parts": []map[string]string{{"text": prompt}}}},
		"generationConfig": map[string]string{"responseMimeType": "application/json"},
	})
	resp, err := geminiPost(s, body)
	if err != nil {
		st.update(p, func() { p.addLog("Gemini failed (%v), falling back to lines", err) })
		return planByLines(p, s.UseDirector)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		st.update(p, func() { p.addLog("Gemini returned %s, falling back to lines", resp.Status) })
		return planByLines(p, s.UseDirector)
	}
	var gr struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if json.NewDecoder(resp.Body).Decode(&gr) != nil ||
		len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return planByLines(p, s.UseDirector)
	}
	if !applyScenePlan(st, p, gr.Candidates[0].Content.Parts[0].Text, "Gemini") {
		return planByLines(p, s.UseDirector)
	}
	return nil
}

// applyScenePlan parses the model's JSON answer and replaces the project's
// scenes with it. Returns false when the answer is not usable. A plan that
// silently loses, duplicates or reorders script words is rejected the same
// way: the run falls back to one scene per line instead of rendering a
// video whose narration no longer matches the script.
func applyScenePlan(st *Store, p *Project, text, via string) bool {
	var plan struct {
		Scenes []struct {
			Text        string   `json:"text"`
			Keywords    string   `json:"keywords"`
			Role        string   `json:"role"`
			Pacing      string   `json:"pacing"`
			Energy      float64  `json:"energy"`
			CaptionMode string   `json:"caption_mode"`
			Transition  string   `json:"transition"`
			Emphasis    []string `json:"emphasis"`
		} `json:"scenes"`
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	if json.Unmarshal([]byte(text), &plan) != nil || len(plan.Scenes) == 0 {
		return false
	}
	var scenes []*Scene
	for _, sc := range plan.Scenes {
		if strings.TrimSpace(sc.Text) != "" {
			scenes = append(scenes, &Scene{
				Text: sc.Text, Keywords: sc.Keywords,
				Role: sc.Role, Pacing: sc.Pacing, Energy: sc.Energy,
				CaptionMode: sc.CaptionMode, Transition: sc.Transition,
				Emphasis: sc.Emphasis,
			})
		}
	}
	if len(scenes) == 0 {
		return false
	}
	if len(scenes) > maxScenes {
		st.update(p, func() {
			p.addLog("%s planned %d scenes, over the %d limit: falling back to one scene per line", via, len(scenes), maxScenes)
		})
		return false
	}
	if err := validateScriptIntegrity(p.Script, scenes); err != nil {
		st.update(p, func() {
			p.addLog("%s changed the script (%v): falling back to one scene per line to keep narration in sync", via, err)
		})
		return false
	}
	s := st.effective(p)
	if s.UseDirector {
		applyDirectorRules(scenes)
	}
	st.update(p, func() {
		p.Scenes = scenes
		if via == "Gemini" {
			p.use().GeminiCalls++
		}
		if s.UseDirector {
			p.addLog("%s planned %d scenes (smart director)", via, len(p.Scenes))
		} else {
			p.addLog("%s planned %d scenes", via, len(p.Scenes))
		}
	})
	return len(p.Scenes) > 0
}

// planByLines is the no-Gemini fallback: one scene per non-empty line,
// keywords extracted locally from the line itself.
func planByLines(p *Project, director bool) error {
	var scenes []*Scene
	for _, raw := range strings.Split(p.Script, "\n") {
		line := strings.TrimSpace(raw)
		line = strings.TrimLeft(line, "-•* ")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, part := range splitScriptLine(line) {
			scenes = append(scenes, &Scene{Text: part, Keywords: keywordsOf(part)})
		}
	}
	if len(scenes) == 0 {
		return fmt.Errorf("no scenes found in the script")
	}
	if len(scenes) > maxScenes {
		return fmt.Errorf("the script makes %d scenes, the limit is %d: split it into shorter scripts", len(scenes), maxScenes)
	}
	if director {
		applyDirectorRules(scenes)
	}
	p.Scenes = scenes
	p.addLog("planned %d %s (no AI: one scene per sentence)", len(scenes), plural(len(scenes), "scene"))
	return nil
}

// plural picks the singular or plural word for n.
func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// splitScriptLine cuts one line of the script into scene-sized pieces: its
// sentences, and any sentence longer than sceneMaxWords in two. A script
// written as one paragraph still becomes several scenes without Gemini.
func splitScriptLine(line string) []string {
	var out []string
	for _, s := range splitSentences(line) {
		out = append(out, splitLong(s)...)
	}
	if len(out) == 0 {
		return []string{line}
	}
	return out
}

// geminiFallbackModels are tried in order when the chosen model is gone (404),
// out of free quota (429) or overloaded (5xx). Model names change often, so
// one fixed name is not enough.
var geminiFallbackModels = []string{"gemini-3.8-flash", "gemini-3.5-flash", "gemini-3-flash", "gemini-flash-latest", "gemini-3.1-flash-lite"}

// geminiPost sends the request to each configured key (several keys can be
// separated by commas or new lines) and, for each key, to the configured
// model and its fallbacks. A refused key (401/403) moves straight to the
// next key; a busy model (429/404/5xx) moves to the next model. The key goes
// in a header, never in the URL, so it cannot leak into error text or logs.
// The caller closes the response body.
func geminiPost(s Settings, body []byte) (*http.Response, error) {
	keys := keyPool(s.GeminiAPIKey)
	if len(keys) == 0 {
		return nil, fmt.Errorf("no Gemini API key")
	}
	models := []string{s.GeminiModel}
	for _, m := range geminiFallbackModels {
		if m != s.GeminiModel {
			models = append(models, m)
		}
	}
	var last error
	for ki, key := range keys {
	keyLoop:
		for _, m := range models {
			u := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", m)
			req, err := http.NewRequest("POST", u, bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-goog-api-key", key)
			resp, err := ffx.HTTPDo(req)
			if err != nil {
				last = fmt.Errorf("%s: %w", m, err)
				continue
			}
			if resp.StatusCode == 400 {
				// Google refuses an invalid key with 400 API_KEY_INVALID
				b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
				resp.Body.Close()
				if strings.Contains(string(b), "API_KEY_INVALID") {
					last = fmt.Errorf("key %d: %s", ki+1, resp.Status)
					break keyLoop
				}
				last = fmt.Errorf("%s: %s", m, resp.Status)
				continue
			}
			switch resp.StatusCode {
			case 401, 403:
				// this key itself is refused: hammering its models will not help
				resp.Body.Close()
				last = fmt.Errorf("key %d: %s", ki+1, resp.Status)
				break keyLoop
			case 404, 429, 500, 502, 503, 504:
				resp.Body.Close()
				last = fmt.Errorf("%s: %s", m, resp.Status)
				continue
			}
			return resp, nil
		}
	}
	return nil, fmt.Errorf("all Gemini keys and models failed, last: %v", last)
}
