package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"strings"
)

// planScenes is the brain: Gemini reads the script and returns scenes with
// English stock-footage keywords. Without a key or with Gemini off, each
// non-empty line becomes a scene with keywords extracted locally.
func planScenes(st *Store, p *Project) error {
	s := st.effective(p)
	if !s.UseGemini || s.GeminiAPIKey == "" {
		st.update(p, func() { p.addLog("Gemini off or no key: one scene per line") })
		return planByLines(p)
	}

	prompt := `You are a video director. Split this script into scenes for a short video.
For each scene return:
- "text": the exact narration sentence(s) from the script, unchanged, in the original language
- "keywords": 2-4 English search keywords for stock footage that visually fits the scene
Return JSON only: {"scenes":[{"text":"...","keywords":"..."}]}
Aim for 4-10 scenes. Script:

` + p.Script

	if openAIConfigured(s) {
		text, err := openAIText(s, prompt)
		if err == nil && applyScenePlan(st, p, text, "script provider") {
			return nil
		}
		st.update(p, func() { p.addLog("script provider failed (%v), falling back", err) })
		if !s.UseGemini || s.GeminiAPIKey == "" {
			return planByLines(p)
		}
	}

	body, _ := json.Marshal(map[string]interface{}{
		"contents":         []map[string]interface{}{{"parts": []map[string]string{{"text": prompt}}}},
		"generationConfig": map[string]string{"responseMimeType": "application/json"},
	})
	resp, err := geminiPost(s, body)
	if err != nil {
		st.update(p, func() { p.addLog("Gemini failed (%v), falling back to lines", err) })
		return planByLines(p)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		st.update(p, func() { p.addLog("Gemini returned %s, falling back to lines", resp.Status) })
		return planByLines(p)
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
		return planByLines(p)
	}
	if !applyScenePlan(st, p, gr.Candidates[0].Content.Parts[0].Text, "Gemini") {
		return planByLines(p)
	}
	return nil
}

// applyScenePlan parses the model's JSON answer and replaces the project's
// scenes with it. Returns false when the answer is not usable.
func applyScenePlan(st *Store, p *Project, text, via string) bool {
	var plan struct {
		Scenes []struct {
			Text     string `json:"text"`
			Keywords string `json:"keywords"`
		} `json:"scenes"`
	}
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	if json.Unmarshal([]byte(text), &plan) != nil || len(plan.Scenes) == 0 {
		return false
	}
	st.update(p, func() {
		p.Scenes = nil
		for _, sc := range plan.Scenes {
			if strings.TrimSpace(sc.Text) != "" {
				p.Scenes = append(p.Scenes, &Scene{Text: sc.Text, Keywords: sc.Keywords})
			}
		}
		if via == "Gemini" {
			p.use().GeminiCalls++
		}
		p.addLog("%s planned %d scenes", via, len(p.Scenes))
	})
	return len(p.Scenes) > 0
}

// planByLines is the no-Gemini fallback: one scene per non-empty line,
// keywords extracted locally from the line itself.
func planByLines(p *Project) error {
	var scenes []*Scene
	for _, raw := range strings.Split(p.Script, "\n") {
		line := strings.TrimSpace(raw)
		line = strings.TrimLeft(line, "-•* ")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		scenes = append(scenes, &Scene{Text: line, Keywords: keywordsOf(line)})
	}
	if len(scenes) == 0 {
		return fmt.Errorf("no scenes found in the script")
	}
	p.Scenes = scenes
	p.addLog("planned %d scenes (one per line)", len(scenes))
	return nil
}

// geminiFallbackModels are tried in order when the chosen model is gone (404),
// out of free quota (429) or overloaded (5xx). Model names change often, so
// one fixed name is not enough.
var geminiFallbackModels = []string{"gemini-3.5-flash", "gemini-3-flash-preview", "gemini-flash-latest", "gemini-3.1-flash-lite"}

// geminiPost sends the request to the configured model and then to the
// fallbacks. The key goes in a header, never in the URL, so it cannot leak
// into error text or logs. The caller closes the response body.
func geminiPost(s Settings, body []byte) (*http.Response, error) {
	models := []string{s.GeminiModel}
	for _, m := range geminiFallbackModels {
		if m != s.GeminiModel {
			models = append(models, m)
		}
	}
	var last error
	for _, m := range models {
		u := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", m)
		req, err := http.NewRequest("POST", u, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", s.GeminiAPIKey)
		resp, err := ffx.HTTPDo(req)
		if err != nil {
			last = fmt.Errorf("%s: %w", m, err)
			continue
		}
		switch resp.StatusCode {
		case 404, 429, 500, 502, 503, 504:
			resp.Body.Close()
			last = fmt.Errorf("%s: %s", m, resp.Status)
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("all Gemini models failed, last: %v", last)
}
