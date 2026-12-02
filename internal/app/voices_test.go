package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVoicePicker(t *testing.T) {
	var cloned string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xi-api-key") != "KEY" {
			http.Error(w, "no", 401)
			return
		}
		switch {
		case r.URL.Path == "/voices" && r.Method == "GET":
			fmt.Fprint(w, `{"voices":[{"voice_id":"v1","name":"Rachel","category":"premade","preview_url":"http://x/p.mp3"}]}`)
		case r.URL.Path == "/voices/add":
			r.ParseMultipartForm(1 << 20)
			cloned = r.FormValue("name")
			f, _, err := r.FormFile("files")
			if err != nil {
				http.Error(w, "nofile", 400)
				return
			}
			b, _ := io.ReadAll(f)
			if len(b) != 4 {
				http.Error(w, "badfile", 400)
				return
			}
			fmt.Fprint(w, `{"voice_id":"clone9"}`)
		case strings.HasPrefix(r.URL.Path, "/text-to-speech/"):
			w.Write([]byte("mp3data"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := elBase
	elBase = srv.URL
	defer func() { elBase = old }()

	st, h := newTestServer(t)
	if r := call(h, "GET", "/api/voices", ""); !strings.Contains(r.Body.String(), `"configured":false`) {
		t.Fatalf("no key must report not configured: %s", r.Body.String())
	}
	if r := call(h, "POST", "/api/voices/clone?name=x&file=a.mp3", "abcd"); r.Code != 400 {
		t.Fatalf("clone without key: %d", r.Code)
	}
	st.Settings.ElevenLabsAPIKey = "KEY"
	if r := call(h, "GET", "/api/voices", ""); !strings.Contains(r.Body.String(), "Rachel") {
		t.Fatalf("%s", r.Body.String())
	}
	if r := call(h, "POST", "/api/voices/clone?name=Me&file=a.mp3", "abcd"); r.Code != 200 || !strings.Contains(r.Body.String(), "clone9") || cloned != "Me" {
		t.Fatalf("%d %s %q", r.Code, r.Body.String(), cloned)
	}
	if r := call(h, "POST", "/api/voices/clone?name=&file=a.mp3", "abcd"); r.Code != 400 {
		t.Fatalf("nameless clone: %d", r.Code)
	}
	r := call(h, "POST", "/api/voices/preview", `{"voice_id":"v1","text":"hi"}`)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "/api/voices/sample/voice_preview_v1_") {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	sample := strings.Split(strings.Split(r.Body.String(), `"url":"`)[1], `"`)[0]
	if r := call(h, "GET", sample, ""); r.Code != 200 || r.Body.String() != "mp3data" {
		t.Fatalf("%d", r.Code)
	}
	if r := call(h, "GET", "/api/voices/sample/settings.json", ""); r.Code != 404 {
		t.Fatalf("only preview files may be served, got %d", r.Code)
	}
	if r := call(h, "POST", "/api/voices/default", `{"voice_id":"v1","lang":"es"}`); r.Code != 200 || st.Settings.VoicesByLang["es"] != "v1" {
		t.Fatalf("per-language default: %d", r.Code)
	}
	if r := call(h, "POST", "/api/voices/default", `{"voice_id":"v2"}`); r.Code != 200 || st.Settings.ElevenLabsVoiceID != "v2" {
		t.Fatalf("default: %d", r.Code)
	}
}
