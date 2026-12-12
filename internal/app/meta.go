package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"frameforge/internal/ffx"
)

// Meta is the post-ready pack of a finished video.
type Meta struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Thumb       string   `json:"thumb,omitempty"` // file name in the project dir
	AI          bool     `json:"ai"`              // written by Gemini, else built from the script
}

func metaPrompt(script string) string {
	if r := []rune(script); len(r) > 3000 {
		script = string(r[:3000])
	}
	return "Write a short social video post for this script, in the SAME language as the script.\n" +
		"Answer with exactly three lines and nothing else:\n" +
		"TITLE: <catchy title, under 70 characters>\n" +
		"DESCRIPTION: <one or two sentences, under 250 characters>\n" +
		"TAGS: <6 to 10 hashtag words separated by commas, no # sign>\n\nScript:\n" + script
}

func cleanTag(t string) string {
	t = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#"))
	t = strings.Join(strings.Fields(t), "")
	if r := []rune(t); len(r) > 30 {
		t = string(r[:30])
	}
	return t
}

// parseMeta reads the three-line Gemini answer; ok is false when it is unusable.
func parseMeta(text string) (Meta, bool) {
	var m Meta
	for _, line := range strings.Split(text, "\n") {
		k, v, found := strings.Cut(strings.TrimSpace(line), ":")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.ToUpper(strings.TrimSpace(strings.Trim(k, "*# "))) {
		case "TITLE":
			m.Title = strings.TrimSpace(strings.Trim(v, "*#"))
		case "DESCRIPTION":
			m.Description = v
		case "TAGS":
			for _, t := range strings.Split(strings.ReplaceAll(v, "،", ","), ",") {
				if t = cleanTag(t); t != "" && len(m.Tags) < 10 {
					m.Tags = append(m.Tags, t)
				}
			}
		}
	}
	if r := []rune(m.Title); len(r) > 100 {
		m.Title = string(r[:100])
	}
	if r := []rune(m.Description); len(r) > 500 {
		m.Description = string(r[:500])
	}
	return m, m.Title != "" && m.Description != ""
}

// fallbackMeta is used without Gemini: title and first words of the script, tags from scene keywords.
func fallbackMeta(title, script string, scenes []*Scene) Meta {
	m := Meta{Title: strings.TrimSpace(title)}
	words := strings.Fields(script)
	if len(words) > 30 {
		words = words[:30]
	}
	m.Description = strings.Join(words, " ")
	seen := map[string]bool{}
	for _, sc := range scenes {
		for _, w := range strings.Fields(sc.Keywords) {
			if w = cleanTag(w); w != "" && !seen[w] && len(m.Tags) < 8 {
				seen[w] = true
				m.Tags = append(m.Tags, w)
			}
		}
	}
	return m
}

// afterDone runs once a render finished: the post pack, then the other formats.
func (st *Store) afterDone(p *Project, out string, total float64) {
	s := st.effective(p)
	if s.MetaPack {
		st.makeMeta(p, s, out, total)
	}
	if s.MultiFormat && !p.Variant {
		st.makeVariants(p)
	}
}

func (st *Store) makeMeta(p *Project, s Settings, out string, total float64) {
	st.mu.Lock()
	title, script := p.Title, p.Script
	scenes := append([]*Scene(nil), p.Scenes...)
	st.mu.Unlock()
	st.update(p, func() { p.addLog("post pack: writing the title, description and hashtags") })
	var m Meta
	ok := false
	if s.UseGemini && s.GeminiAPIKey != "" {
		if text, err := geminiText(s, metaPrompt(script)); err == nil {
			m, ok = parseMeta(text)
			m.AI = ok
		} else {
			st.update(p, func() { p.addLog("post pack: Gemini failed (%v), using the script text", err) })
		}
	}
	if !ok {
		st.mu.Lock()
		m = fallbackMeta(title, script, scenes)
		st.mu.Unlock()
	}
	// thumbnail: the middle of the first scene, which is where its own picture is
	at := 1.0
	if len(scenes) > 0 && scenes[0].Duration > 0 {
		at = scenes[0].Duration / 2
	}
	if total > 0 && at > total-0.3 {
		at = total / 2
	}
	if at < 0.2 {
		at = 0.2
	}
	thumb := "thumb.jpg"
	tmp := filepath.Join(p.dir, "thumb.tmp.jpg")
	if err := ffx.Run("ffmpeg", "-y", "-ss", fmt.Sprintf("%.2f", at), "-i", out, "-frames:v", "1", "-q:v", "3", tmp); err == nil {
		if os.Rename(tmp, filepath.Join(p.dir, thumb)) == nil {
			m.Thumb = thumb
		}
	}
	os.Remove(tmp)
	st.update(p, func() {
		p.Meta = &m
		p.addLog("post pack ready: title, description, %d hashtags%s", len(m.Tags), map[bool]string{true: ", thumbnail", false: ""}[m.Thumb != ""])
	})
}

func registerMetaRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/projects/{id}/meta", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		var m *Meta
		if ok {
			m = p.Meta
		}
		id := r.PathValue("id")
		st.mu.Unlock()
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		if m == nil {
			writeJSON(w, map[string]interface{}{"ready": false})
			return
		}
		thumb := ""
		if m.Thumb != "" {
			thumb = "/files/" + id + "/" + m.Thumb
		}
		writeJSON(w, map[string]interface{}{"ready": true, "title": m.Title, "description": m.Description,
			"tags": m.Tags, "thumb_url": thumb, "ai": m.AI})
	})
}
