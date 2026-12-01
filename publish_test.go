package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishNotConfigured(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "a")
	p.Status, p.Output = "done", "output.mp4"
	if r := call(h, "POST", "/api/projects/"+p.ID+"/publish/youtube", `{}`); r.Code != 400 || !strings.Contains(r.Body.String(), "not connected") {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	if r := call(h, "GET", "/api/publish/youtube/auth", ""); r.Code != 400 {
		t.Fatalf("auth without client must be 400, got %d", r.Code)
	}
	r := call(h, "GET", "/api/publish/status", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"connected":false`) {
		t.Fatalf("%s", r.Body.String())
	}
	p.Status = "draft"
	if r := call(h, "POST", "/api/projects/"+p.ID+"/publish/youtube", `{}`); r.Code != 400 || !strings.Contains(r.Body.String(), "render") {
		t.Fatalf("unrendered project: %d %s", r.Code, r.Body.String())
	}
}

func TestRefreshTokenNotSettableFromForm(t *testing.T) {
	st, h := newTestServer(t)
	st.Settings.YouTubeRefreshToken = "real-token-1234"
	r := call(h, "POST", "/api/settings", `{"youtube_refresh_token":"evil","youtube_client_id":"cid"}`)
	if r.Code != 200 || st.Settings.YouTubeRefreshToken != "real-token-1234" {
		t.Fatalf("token changed: %q", st.Settings.YouTubeRefreshToken)
	}
	if strings.Contains(call(h, "GET", "/api/settings", "").Body.String(), "real-token-1234") {
		t.Fatal("refresh token leaked")
	}
}

func TestYouTubeUploadFlow(t *testing.T) {
	var uploaded int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			r.ParseForm()
			if r.Form.Get("refresh_token") != "rt" {
				http.Error(w, "bad", 400)
				return
			}
			fmt.Fprint(w, `{"access_token":"at"}`)
		case r.URL.Path == "/upload" && r.Method == "POST":
			if r.Header.Get("Authorization") != "Bearer at" || !strings.Contains(r.URL.RawQuery, "resumable") {
				http.Error(w, "bad", 401)
				return
			}
			w.Header().Set("Location", srv.URL+"/put")
		case r.URL.Path == "/put" && r.Method == "PUT":
			n := 0
			buf := make([]byte, 512)
			for {
				k, err := r.Body.Read(buf)
				n += k
				if err != nil {
					break
				}
			}
			uploaded = n
			fmt.Fprint(w, `{"id":"abc123"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ytTokenURL, ytUploadURL = srv.URL+"/token", srv.URL+"/upload"
	f := filepath.Join(t.TempDir(), "v.mp4")
	os.WriteFile(f, []byte(strings.Repeat("x", 3000)), 0o644)
	s := Settings{YouTubeClientID: "c", YouTubeClientSecret: "s", YouTubeRefreshToken: "rt"}
	link, err := ytUpload(s, f, publishRequest{Title: "t", Privacy: "weird"})
	if err != nil || link != "https://youtu.be/abc123" || uploaded != 3000 {
		t.Fatalf("%q %v %d", link, err, uploaded)
	}
}

func TestOAuthState(t *testing.T) {
	s := newState("youtube")
	if takeState(s, "tiktok") {
		t.Fatal("state must be bound to its provider")
	}
	if !takeState(s, "youtube") || takeState(s, "youtube") {
		t.Fatal("state must work once")
	}
}
