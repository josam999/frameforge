package app

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Voice picker: list the ElevenLabs voices on the user's account, preview one
// with a sample line, and clone a voice from an uploaded recording. Nothing
// here runs without an ElevenLabs key in Settings.

var elBase = "https://api.elevenlabs.io/v1"

type voiceInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Preview     string `json:"preview_url,omitempty"`
	Gender      string `json:"gender"` // male | female | neutral | unknown (from ElevenLabs labels)
	Accent      string `json:"accent,omitempty"`
	Description string `json:"description,omitempty"`
	// Paid is true when the API refuses this voice on the free plan. Measured on
	// the free plan: category "professional" (library) voices answer 402
	// paid_plan_required, premade voices work. Other categories are not
	// flagged; a real 402 still shows up as an error at render time.
	Paid bool `json:"paid"`
}

func elRequest(method, path, key string, body io.Reader, ctype string) ([]byte, error) {
	req, err := http.NewRequest(method, elBase+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("xi-api-key", key)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := ffx.HTTPDo(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("elevenlabs: %s %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	return b, nil
}

// voiceNeedsPaid reports whether the API refuses this voice category on the
// given plan tier ("free" or ""): only non-premade library categories.
func voiceNeedsPaid(category, tier string) bool {
	if tier != "free" && tier != "" {
		return false
	}
	switch category {
	case "professional", "library", "shared":
		return true
	}
	return false
}

func listVoices(key string) ([]voiceInfo, error) {
	tier := planTier(key)
	b, err := elRequest("GET", "/voices", key, nil, "")
	if err != nil {
		return nil, err
	}
	var r struct {
		Voices []struct {
			ID       string            `json:"voice_id"`
			Name     string            `json:"name"`
			Category string            `json:"category"`
			Preview  string            `json:"preview_url"`
			Desc     string            `json:"description"`
			Labels   map[string]string `json:"labels"`
		} `json:"voices"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, errors.New("elevenlabs: unreadable voice list")
	}
	out := []voiceInfo{}
	for _, v := range r.Voices {
		g := strings.ToLower(v.Labels["gender"])
		if g != "male" && g != "female" && g != "neutral" {
			g = "unknown"
		}
		out = append(out, voiceInfo{ID: v.ID, Name: v.Name, Category: v.Category, Preview: v.Preview,
			Gender: g, Accent: v.Labels["accent"], Description: v.Desc, Paid: voiceNeedsPaid(v.Category, tier)})
	}
	return out, nil
}

const maxVoiceSample = 25 << 20

// cloneVoice uploads one recording and returns the new voice id.
func cloneVoice(key, name, filename string, sample io.Reader) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("اكتب اسم للصوت الأول")
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("name", name)
	fw, err := mw.CreateFormFile("files", filepath.Base(filename))
	if err != nil {
		return "", err
	}
	n, err := io.Copy(fw, io.LimitReader(sample, maxVoiceSample+1))
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("التسجيل فاضي: سجّل تاني")
	}
	if n > maxVoiceSample {
		return "", fmt.Errorf("recording is larger than %d MB", maxVoiceSample>>20)
	}
	mw.Close()
	b, err := elRequest("POST", "/voices/add", key, &buf, mw.FormDataContentType())
	if err != nil {
		return "", err
	}
	var r struct {
		ID string `json:"voice_id"`
	}
	if json.Unmarshal(b, &r) != nil || r.ID == "" {
		return "", errors.New("ElevenLabs مردّش بمعرّف صوت: جرب تاني")
	}
	return r.ID, nil
}

func registerVoiceRoutes(mux *http.ServeMux, st *Store) {
	key := func() string {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.Settings.ElevenLabsAPIKey
	}
	mux.HandleFunc("GET /api/voices", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		if k == "" {
			writeJSON(w, map[string]interface{}{"configured": false, "voices": []voiceInfo{}})
			return
		}
		v, err := listVoices(k)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, map[string]interface{}{"configured": true, "plan": planTier(k), "voices": v})
	})
	mux.HandleFunc("GET /api/voices/models", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		if k == "" {
			writeJSON(w, map[string]interface{}{"configured": false, "models": []modelInfo{}})
			return
		}
		m, err := listModels(k)
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		st.mu.Lock()
		sel := st.Settings.ElevenLabsModel
		st.mu.Unlock()
		best := ""
		if len(m) > 0 {
			best = m[0].ID
		}
		writeJSON(w, map[string]interface{}{"configured": true, "models": m, "best": best, "selected": sel})
	})
	mux.HandleFunc("POST /api/voices/preview", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		var in struct {
			VoiceID string `json:"voice_id"`
			Text    string `json:"text"`
			Model   string `json:"model"`
		}
		if err := decode(r, &in); err != nil || in.VoiceID == "" {
			http.Error(w, "اختار صوت", 400)
			return
		}
		if k == "" {
			http.Error(w, "ضيف مفتاح ElevenLabs في الإعدادات الأول", 400)
			return
		}
		if strings.TrimSpace(in.Text) == "" {
			in.Text = "Hello, this is how I sound."
		}
		if len([]rune(in.Text)) > 200 {
			in.Text = string([]rune(in.Text)[:200])
		}
		name := "voice_preview_" + url.PathEscape(strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '_'
		}, in.VoiceID)) + ".mp3"
		out := filepath.Join(st.dir, "cache", name)
		st.mu.Lock()
		cur := st.Settings
		st.mu.Unlock()
		model := in.Model
		if model == "" {
			model = resolveModel(cur)
		}
		sum := sha1.Sum([]byte(in.Text + "|" + model))
		out = strings.TrimSuffix(out, ".mp3") + "_" + hex.EncodeToString(sum[:4]) + ".mp3"
		name = filepath.Base(out)
		if _, err := elevenLabsTTS(in.Text, k, in.VoiceID, model, out); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, map[string]string{"url": "/api/voices/sample/" + name})
	})
	mux.HandleFunc("GET /api/voices/sample/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if !strings.HasPrefix(name, "voice_preview_") || !strings.HasSuffix(name, ".mp3") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, filepath.Join(st.dir, "cache", name))
	})
	mux.HandleFunc("POST /api/voices/clone", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		if k == "" {
			http.Error(w, "ضيف مفتاح ElevenLabs في الإعدادات الأول", 400)
			return
		}
		id, err := cloneVoice(k, r.URL.Query().Get("name"), r.URL.Query().Get("file"), http.MaxBytesReader(w, r.Body, maxVoiceSample+1<<20))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"id": id})
	})
	mux.HandleFunc("DELETE /api/voices/{id}", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		if k == "" {
			http.Error(w, "ضيف مفتاح ElevenLabs في الإعدادات الأول", 400)
			return
		}
		if _, err := elRequest("DELETE", "/voices/"+url.PathEscape(r.PathValue("id")), k, nil, ""); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
	// engine choice: "" = best model the key supports
	mux.HandleFunc("POST /api/voices/model", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model string `json:"model"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		in.Model = strings.TrimSpace(in.Model)
		if in.Model != "" {
			if k := key(); k != "" {
				m, err := listModels(k)
				ok := false
				for _, x := range m {
					ok = ok || x.ID == in.Model
				}
				if err == nil && !ok {
					http.Error(w, "المفتاح ده مش بيدعم الموديل ده: اختار موديل تاني في الإعدادات", 400)
					return
				}
			}
		}
		st.mu.Lock()
		st.Settings.ElevenLabsModel = in.Model
		err := saveSettings(st.dir, st.Settings)
		st.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]string{"status": "ok", "model": in.Model})
	})
	// default voice, overall or per language
	mux.HandleFunc("POST /api/voices/default", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			VoiceID string `json:"voice_id"`
			Lang    string `json:"lang"`
		}
		if err := decode(r, &in); err != nil || strings.TrimSpace(in.VoiceID) == "" {
			http.Error(w, "اختار صوت", 400)
			return
		}
		st.mu.Lock()
		if in.Lang == "" {
			st.Settings.ElevenLabsVoiceID = in.VoiceID
		} else {
			if _, ok := langByCode(in.Lang); !ok {
				st.mu.Unlock()
				http.Error(w, "اللغة دي مش مدعومة: اختار لغة من القايمة", 400)
				return
			}
			if st.Settings.VoicesByLang == nil {
				st.Settings.VoicesByLang = map[string]string{}
			}
			st.Settings.VoicesByLang[in.Lang] = in.VoiceID
		}
		err := saveSettings(st.dir, st.Settings)
		st.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
}

func init() { extraRoutes = append(extraRoutes, registerVoiceRoutes) }

var _ = os.Remove

// ---- models ----

const fallbackElevenModel = "eleven_multilingual_v2"

// modelRank orders text-to-speech models from highest to lowest expected
// quality. This ordering is an estimate (ElevenLabs does not publish a score
// through the API): newest full-quality models first, then the "conversational"
// variant, then the cheaper low-latency Turbo and Flash models. Models the key
// reports that are not listed here go last.
var modelRank = []string{
	"eleven_v4", "eleven_v3", "eleven_multilingual_v2", "eleven_v4_turbo",
	"eleven_v3_conversational", "eleven_turbo_v2_5", "eleven_flash_v2_5",
	"eleven_turbo_v2", "eleven_flash_v2",
}

type modelInfo struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Languages int     `json:"languages"`
	MaxChars  int     `json:"max_chars"`
	Cost      float64 `json:"cost"` // credits per character (1 = full price)
}

func rankOf(id string) int {
	for i, m := range modelRank {
		if m == id {
			return i
		}
	}
	return len(modelRank)
}

// listModels returns the text-to-speech models this key can use, best first.
func listModels(key string) ([]modelInfo, error) {
	b, err := elRequest("GET", "/models", key, nil, "")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID    string            `json:"model_id"`
		Name  string            `json:"name"`
		TTS   bool              `json:"can_do_text_to_speech"`
		Langs []json.RawMessage `json:"languages"`
		Max   int               `json:"maximum_text_length_per_request"`
		Rates struct {
			Mult float64 `json:"character_cost_multiplier"`
		} `json:"model_rates"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, errors.New("elevenlabs: unreadable model list")
	}
	out := []modelInfo{}
	for _, m := range raw {
		if m.TTS {
			out = append(out, modelInfo{m.ID, m.Name, len(m.Langs), m.Max, m.Rates.Mult})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return rankOf(out[i].ID) < rankOf(out[j].ID) })
	return out, nil
}

var (
	bestModelMu    sync.Mutex
	bestModelCache = map[string]struct {
		id string
		at time.Time
	}{}
	planMu    sync.Mutex
	planCache = map[string]struct {
		tier string
		at   time.Time
	}{}
)

// bestModel is the top-ranked model the key supports, cached for an hour.
// If the list cannot be read it falls back to eleven_multilingual_v2.
func bestModel(key string) string {
	bestModelMu.Lock()
	defer bestModelMu.Unlock()
	if c, ok := bestModelCache[key]; ok && time.Since(c.at) < time.Hour {
		return c.id
	}
	id := fallbackElevenModel
	if m, err := listModels(key); err == nil && len(m) > 0 {
		id = m[0].ID
	} else {
		return id // do not cache a failure
	}
	bestModelCache[key] = struct {
		id string
		at time.Time
	}{id, time.Now()}
	return id
}

// resolveModel is the model a render uses: the saved choice, else the best
// the key supports.
func resolveModel(s Settings) string {
	if s.ElevenLabsModel != "" {
		return s.ElevenLabsModel
	}
	if s.ElevenLabsAPIKey == "" {
		return fallbackElevenModel
	}
	return bestModel(s.ElevenLabsAPIKey)
}

// planTier returns the ElevenLabs subscription tier ("free", "starter", ...),
// or "" when it cannot be read. Cached for ten minutes.
func planTier(key string) string {
	planMu.Lock()
	defer planMu.Unlock()
	if c, ok := planCache[key]; ok && time.Since(c.at) < 10*time.Minute {
		return c.tier
	}
	b, err := elRequest("GET", "/user/subscription", key, nil, "")
	if err != nil {
		return ""
	}
	var r struct {
		Tier string `json:"tier"`
	}
	json.Unmarshal(b, &r)
	planCache[key] = struct {
		tier string
		at   time.Time
	}{r.Tier, time.Now()}
	return r.Tier
}
