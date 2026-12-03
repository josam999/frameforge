package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The OpenAI-compatible provider posts chat/completions and reads the first
// choice; the key goes in an Authorization header, never in the URL.
func TestOpenAIText(t *testing.T) {
	var gotAuth, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Model string `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		w.Write([]byte(`{"choices":[{"message":{"content":"line one\nline two"}}]}`))
	}))
	defer srv.Close()

	s := Settings{OpenAICompat: true, OpenAIBaseURL: srv.URL, OpenAIKey: "k", OpenAIModel: "m1"}
	out, err := openAIText(s, "hi")
	if err != nil || out != "line one\nline two" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if gotAuth != "Bearer k" || gotModel != "m1" {
		t.Fatalf("auth=%q model=%q", gotAuth, gotModel)
	}

	// no key: no Authorization header (Ollama)
	gotAuth = "x"
	s.OpenAIKey = ""
	if _, err := openAIText(s, "hi"); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "" {
		t.Fatalf("keyless request sent auth %q", gotAuth)
	}
}

func TestOpenAIConfiguredAndNormalize(t *testing.T) {
	if openAIConfigured(Settings{}) {
		t.Fatal("off by default")
	}
	if openAIConfigured(Settings{OpenAICompat: true, OpenAIBaseURL: "http://x", OpenAIModel: ""}) {
		t.Fatal("model required")
	}
	if !openAIConfigured(Settings{OpenAICompat: true, OpenAIBaseURL: "http://x", OpenAIModel: "m"}) {
		t.Fatal("configured")
	}
	s := Settings{OpenAIBaseURL: "api.deepseek.com/v1/"}
	s.normalize()
	if s.OpenAIBaseURL != "https://api.deepseek.com/v1" {
		t.Fatalf("normalize: %q", s.OpenAIBaseURL)
	}
}

// Script generation prefers the configured provider and reports ai=true.
func TestGenerateScriptViaOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":"أول سطر\nتاني سطر\nتالت سطر"}}]}`))
	}))
	defer srv.Close()
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.Settings.OpenAICompat = true
	st.Settings.OpenAIBaseURL = srv.URL
	st.Settings.OpenAIModel = "m"
	st.Settings.UseGemini = false
	text, ai, warn, err := st.generateScriptWarn(scriptRequest{Idea: "قهوة", Seconds: 45})
	if err != nil || !ai || warn != "" {
		t.Fatalf("ai=%v warn=%q err=%v", ai, warn, err)
	}
	if strings.Count(text, "\n") != 2 {
		t.Fatalf("script: %q", text)
	}
}
