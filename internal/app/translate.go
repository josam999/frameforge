package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Multi-language output: one finished script becomes one project per target
// language. Each copy has translated scene text, the same footage, its own
// narration (Google TTS in that language, or ElevenLabs multilingual) and its
// own captions. Translation uses Gemini when a key is set, otherwise the free
// Google translate endpoint.

type langInfo struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

var languages = []langInfo{
	{"ar", "Arabic", "العربية"}, {"en", "English", "English"}, {"es", "Spanish", "Español"},
	{"fr", "French", "Français"}, {"de", "German", "Deutsch"}, {"tr", "Turkish", "Türkçe"},
	{"pt", "Portuguese", "Português"}, {"it", "Italian", "Italiano"}, {"ru", "Russian", "Русский"},
	{"hi", "Hindi", "हिन्दी"}, {"id", "Indonesian", "Bahasa Indonesia"}, {"ur", "Urdu", "اردو"},
}

func langByCode(code string) (langInfo, bool) {
	for _, l := range languages {
		if l.Code == code {
			return l, true
		}
	}
	return langInfo{}, false
}

var gtxURL = "https://translate.googleapis.com/translate_a/single"

// gtxTranslate uses the free Google endpoint, one text at a time.
func gtxTranslate(text, lang string) (string, error) {
	u := gtxURL + "?client=gtx&sl=auto&dt=t&tl=" + url.QueryEscape(lang) + "&q=" + url.QueryEscape(text)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := ffx.HTTPDo(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translate: %s", resp.Status)
	}
	var raw []interface{}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil || len(raw) == 0 {
		return "", errors.New("translate: unreadable answer")
	}
	parts, _ := raw[0].([]interface{})
	var sb strings.Builder
	for _, p := range parts {
		if seg, ok := p.([]interface{}); ok && len(seg) > 0 {
			if s, ok := seg[0].(string); ok {
				sb.WriteString(s)
			}
		}
	}
	if strings.TrimSpace(sb.String()) == "" {
		return "", errors.New("translate: empty answer")
	}
	return sb.String(), nil
}

// translateTexts translates every text into lang, keeping order and count.
func translateTexts(s Settings, texts []string, lang string) ([]string, error) {
	li, ok := langByCode(lang)
	if !ok {
		return nil, fmt.Errorf("unsupported language %q", lang)
	}
	if s.UseGemini && s.GeminiAPIKey != "" {
		in, _ := json.Marshal(texts)
		out, err := geminiText(s, "Translate every string in this JSON array to "+li.Name+
			". Keep the same order and the same number of items, keep the tone, and return only a JSON array of strings.\n"+string(in))
		if err == nil {
			out = strings.TrimSpace(out)
			out = strings.TrimPrefix(out, "```json")
			out = strings.TrimPrefix(out, "```")
			out = strings.TrimSuffix(out, "```")
			var res []string
			if json.Unmarshal([]byte(strings.TrimSpace(out)), &res) == nil && len(res) == len(texts) {
				return res, nil
			}
		}
		// fall through to the free translator
	}
	res := make([]string, len(texts))
	for i, t := range texts {
		r, err := gtxTranslate(t, lang)
		if err != nil {
			return nil, err
		}
		res[i] = r
	}
	return res, nil
}

// translateProject makes a draft copy of p in another language.
func (st *Store) translateProject(p *Project, lang string) (*Project, error) {
	st.mu.Lock()
	if isWorking(p.Status) {
		st.mu.Unlock()
		return nil, errBusy
	}
	if len(p.Scenes) == 0 {
		st.mu.Unlock()
		return nil, errors.New("run the project once (or add scenes) before translating it")
	}
	texts := make([]string, len(p.Scenes))
	for i, sc := range p.Scenes {
		texts[i] = sc.Text
	}
	title := p.Title
	style := p.Style
	styleName := p.StyleName
	scenes := make([]Scene, len(p.Scenes))
	for i, sc := range p.Scenes {
		scenes[i] = *sc
	}
	srcDir := p.dir
	s := st.Settings
	st.mu.Unlock()

	tr, err := translateTexts(s, texts, lang)
	if err != nil {
		return nil, err
	}
	np, err := st.newProject(title+" ["+lang+"]", strings.Join(tr, "\n"))
	if err != nil {
		return nil, err
	}
	for i := range scenes {
		sc := scenes[i]
		sc.Text = tr[i]
		sc.VoiceID = "" // the source voice speaks another language
		sc.Duration = 0
		sc.narration = ""
		if sc.Media != "" {
			if err := ffx.CopyFile(filepath.Join(srcDir, sc.Media), filepath.Join(np.dir, sc.Media)); err != nil {
				sc.Media, sc.MediaKind = "", ""
			}
		}
		np.Scenes = append(np.Scenes, &sc)
	}
	st.update(np, func() {
		np.Lang = lang
		if s.UseGemini && s.GeminiAPIKey != "" {
			np.use().GeminiCalls++
		}
		np.Style, np.StyleName = style, styleName
		np.addLog("translated copy of %q into %s", title, lang)
	})
	return np, nil
}

// voiceFor picks the ElevenLabs voice for a project's language.
func voiceFor(s Settings, lang string) string {
	if v := s.VoicesByLang[lang]; v != "" && lang != "" {
		return v
	}
	return s.ElevenLabsVoiceID
}

func init() {
	extraRoutes = append(extraRoutes, func(mux *http.ServeMux, st *Store) {
		mux.HandleFunc("GET /api/languages", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, languages)
		})
		mux.HandleFunc("POST /api/projects/{id}/translate", func(w http.ResponseWriter, r *http.Request) {
			p, ok := st.lookup(r.PathValue("id"))
			if !ok {
				http.Error(w, "not found", 404)
				return
			}
			var in struct {
				Langs []string `json:"langs"`
				Run   bool     `json:"run"`
			}
			if err := decode(r, &in); err != nil || len(in.Langs) == 0 {
				http.Error(w, "pick at least one language", 400)
				return
			}
			var ids []string
			for _, l := range in.Langs {
				np, err := st.translateProject(p, l)
				if err != nil {
					code := 400
					if errors.Is(err, errBusy) {
						code = 409
					}
					http.Error(w, fmt.Sprintf("%s: %v", l, err), code)
					return
				}
				ids = append(ids, np.ID)
				if in.Run {
					st.enqueue(np)
				}
			}
			writeJSON(w, map[string]interface{}{"ids": ids})
		})
	})
}

var _ = os.Remove
