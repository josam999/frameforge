package app

import (
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func init() { extraRoutes = append(extraRoutes, registerCaptionRoutes) }

// captionPreviewText is shown when the request brings no text of its own.
const captionPreviewText = "هذا مثال على شكل الكابشن في الفيديو Caption preview"

// setCaptions stores (or clears, with nil) a project's caption override. A
// finished video goes back to draft so the next run uses the new look.
func (st *Store) setCaptions(p *Project, c *CaptionCfg) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if isWorking(p.Status) {
		return errBusy
	}
	if c != nil {
		n := captionOf(c.apply(st.Settings)) // normalized copy
		c = &n
	}
	p.Captions = c
	if p.Status == "done" {
		p.Status, p.Output, p.Subtitles = "draft", "", ""
	}
	st.saveProjectLocked(p)
	return nil
}

// captionPreviewFrame renders one still frame of the caption look on a plain
// background, with the same ASS script and fonts as a real render.
func (st *Store) captionPreviewFrame(s Settings, text string) ([]byte, error) {
	if !assAvailable() {
		return nil, fmt.Errorf("ffmpeg has no libass, styled captions are not available")
	}
	if strings.TrimSpace(text) == "" {
		text = captionPreviewText
	}
	if len([]rune(text)) > 200 {
		text = string([]rune(text)[:200])
	}
	w, h := s.frameSize()
	font := s.CaptionFont
	if font == "" {
		arabic := arabicRe.MatchString(text)
		var ok bool
		if font, ok = st.defaultCaptionFont(arabic); !ok {
			// a fresh install has no font yet; the render downloads one, so the
			// preview must too, or it shows boxes and looks broken
			if _, err := st.installRecommendedFont("tajawal"); err == nil {
				font, _ = st.defaultCaptionFont(arabic)
			}
		}
	}
	dir, err := os.MkdirTemp("", "ffcap")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	sc := []*Scene{{Text: text, Duration: 3}}
	ass := buildASS(sc, []float64{0}, []float64{3}, capOptsOf(s, w, h, font))
	assPath := filepath.Join(dir, "c.ass")
	if err := os.WriteFile(assPath, []byte(ass), 0o644); err != nil {
		return nil, err
	}
	f := "ass=filename=" + ffEscape(assPath)
	if _, err := os.Stat(st.fontsDir()); err == nil {
		f += ":fontsdir=" + ffEscape(st.fontsDir())
	}
	out := filepath.Join(dir, "f.png")
	err = ffx.Run("ffmpeg", "-y", "-f", "lavfi", "-i", fmt.Sprintf("color=c=0x2f4a6d:s=%dx%d:d=3:r=10", w, h),
		"-vf", f, "-ss", "1.2", "-frames:v", "1", out)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func registerCaptionRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/projects/{id}/captions", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		eff := captionOf(st.effective(p))
		st.mu.Lock()
		over := p.Captions
		st.mu.Unlock()
		writeJSON(w, map[string]interface{}{"override": over, "effective": eff})
	})
	mux.HandleFunc("PUT /api/projects/{id}/captions", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var in CaptionCfg
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		if err := st.setCaptions(p, &in); err != nil {
			code := 400
			if err == errBusy {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]interface{}{"override": p.Captions})
	})
	mux.HandleFunc("DELETE /api/projects/{id}/captions", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		if err := st.setCaptions(p, nil); err != nil {
			code := 400
			if err == errBusy {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
	// still preview of a caption look: global settings + the given overrides
	mux.HandleFunc("POST /api/captions/preview", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Captions    *CaptionCfg `json:"captions"`
			ProjectID   string      `json:"project_id"`
			Orientation string      `json:"orientation"`
			Text        string      `json:"text"`
		}
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		st.mu.Lock()
		s := st.Settings
		st.mu.Unlock()
		if p, ok := st.lookup(in.ProjectID); ok && in.ProjectID != "" {
			s = st.effective(p)
		}
		if in.Captions != nil {
			s = in.Captions.apply(s)
		}
		switch in.Orientation {
		case "vertical", "horizontal", "square":
			s.Orientation = in.Orientation
		}
		png, err := st.captionPreviewFrame(s, in.Text)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(png)
	})
}
