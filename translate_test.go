package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTranslateProject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		fmt.Fprintf(w, `[[["[%s] %s","%s",null,null,1]],null,"en"]`, r.URL.Query().Get("tl"), q, q)
	}))
	defer srv.Close()
	old := gtxURL
	gtxURL = srv.URL
	defer func() { gtxURL = old }()

	st, h := newTestServer(t)
	st.Settings.UseGemini = false
	p, _ := st.newProject("Demo", "a\nb")
	p.Scenes = []*Scene{{Text: "hello", Keywords: "k", VoiceID: "v1"}, {Text: "world"}}
	r := call(h, "POST", "/api/projects/"+p.ID+"/translate", `{"langs":["es"]}`)
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	if len(st.Projects) != 2 {
		t.Fatalf("want a copy, have %d projects", len(st.Projects))
	}
	for _, np := range st.Projects {
		if np.ID == p.ID {
			continue
		}
		if np.Lang != "es" || np.Scenes[0].Text != "[es] hello" || np.Scenes[0].VoiceID != "" || np.Scenes[0].Keywords != "k" {
			t.Fatalf("bad copy: %+v %+v", np, np.Scenes[0])
		}
		if !strings.Contains(np.Title, "[es]") {
			t.Fatal(np.Title)
		}
	}
	if r := call(h, "POST", "/api/projects/"+p.ID+"/translate", `{"langs":["xx"]}`); r.Code != 400 {
		t.Fatalf("unknown language must be 400, got %d", r.Code)
	}
	if v := voiceFor(Settings{ElevenLabsVoiceID: "d", VoicesByLang: map[string]string{"es": "vs"}}, "es"); v != "vs" {
		t.Fatal(v)
	}
}
