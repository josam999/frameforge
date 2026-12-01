package app

import (
	"bytes"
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
	"strings"
)

// Voice picker: list the ElevenLabs voices on the user's account, preview one
// with a sample line, and clone a voice from an uploaded recording. Nothing
// here runs without an ElevenLabs key in Settings.

var elBase = "https://api.elevenlabs.io/v1"

type voiceInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Preview  string `json:"preview_url,omitempty"`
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

func listVoices(key string) ([]voiceInfo, error) {
	b, err := elRequest("GET", "/voices", key, nil, "")
	if err != nil {
		return nil, err
	}
	var r struct {
		Voices []struct {
			ID       string `json:"voice_id"`
			Name     string `json:"name"`
			Category string `json:"category"`
			Preview  string `json:"preview_url"`
		} `json:"voices"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, errors.New("elevenlabs: unreadable voice list")
	}
	out := []voiceInfo{}
	for _, v := range r.Voices {
		out = append(out, voiceInfo{v.ID, v.Name, v.Category, v.Preview})
	}
	return out, nil
}

const maxVoiceSample = 25 << 20

// cloneVoice uploads one recording and returns the new voice id.
func cloneVoice(key, name, filename string, sample io.Reader) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("give the voice a name")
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
		return "", errors.New("empty recording")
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
		return "", errors.New("elevenlabs did not return a voice id")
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
		writeJSON(w, map[string]interface{}{"configured": true, "voices": v})
	})
	mux.HandleFunc("POST /api/voices/preview", func(w http.ResponseWriter, r *http.Request) {
		k := key()
		var in struct {
			VoiceID string `json:"voice_id"`
			Text    string `json:"text"`
		}
		if err := decode(r, &in); err != nil || in.VoiceID == "" {
			http.Error(w, "voice_id required", 400)
			return
		}
		if k == "" {
			http.Error(w, "add the ElevenLabs key in Settings first", 400)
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
		if err := elevenLabsTTS(in.Text, k, in.VoiceID, out); err != nil {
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
			http.Error(w, "add the ElevenLabs key in Settings first", 400)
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
			http.Error(w, "add the ElevenLabs key in Settings first", 400)
			return
		}
		if _, err := elRequest("DELETE", "/voices/"+url.PathEscape(r.PathValue("id")), k, nil, ""); err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
	// default voice, overall or per language
	mux.HandleFunc("POST /api/voices/default", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			VoiceID string `json:"voice_id"`
			Lang    string `json:"lang"`
		}
		if err := decode(r, &in); err != nil || strings.TrimSpace(in.VoiceID) == "" {
			http.Error(w, "voice_id required", 400)
			return
		}
		st.mu.Lock()
		if in.Lang == "" {
			st.Settings.ElevenLabsVoiceID = in.VoiceID
		} else {
			if _, ok := langByCode(in.Lang); !ok {
				st.mu.Unlock()
				http.Error(w, "unsupported language", 400)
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
