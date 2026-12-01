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

	body, _ := json.Marshal(map[string]interface{}{
		"contents":         []map[string]interface{}{{"parts": []map[string]string{{"text": prompt}}}},
		"generationConfig": map[string]string{"responseMimeType": "application/json"},
	})
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s",
		s.GeminiModel, s.GeminiAPIKey)
	greq, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return planByLines(p)
	}
	greq.Header.Set("Content-Type", "application/json")
	resp, err := ffx.HTTPDo(greq)
	if err != nil {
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
	var plan struct {
		Scenes []struct {
			Text     string `json:"text"`
			Keywords string `json:"keywords"`
		} `json:"scenes"`
	}
	text := strings.TrimSpace(gr.Candidates[0].Content.Parts[0].Text)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	if json.Unmarshal([]byte(text), &plan) != nil || len(plan.Scenes) == 0 {
		return planByLines(p)
	}
	st.update(p, func() {
		p.Scenes = nil
		for _, sc := range plan.Scenes {
			if strings.TrimSpace(sc.Text) != "" {
				p.Scenes = append(p.Scenes, &Scene{Text: sc.Text, Keywords: sc.Keywords})
			}
		}
		p.use().GeminiCalls++
		p.addLog("Gemini planned %d scenes", len(p.Scenes))
	})
	return nil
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
