package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Instagram flow: resumable container, byte upload to the returned uri,
// processing poll, publish. Tested against a mock; the real API is untested
// (no token).
func TestIGUploadFlow(t *testing.T) {
	var uploaded int64
	var published bool
	aiPollEvery, igPollEvery = time.Millisecond, time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/u1/media":
			if r.URL.Query().Get("media_type") != "REELS" || r.URL.Query().Get("upload_type") != "resumable" {
				t.Errorf("bad container params: %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"id":"c1","uri":"` + srvURL(r) + `/rupload"}`))
		case r.Method == "POST" && r.URL.Path == "/rupload":
			if r.Header.Get("Authorization") != "OAuth tok" {
				t.Errorf("bad upload auth")
			}
			uploaded, _ = io.Copy(io.Discard, r.Body)
			w.Write([]byte(`{}`))
		case r.Method == "GET" && r.URL.Path == "/c1":
			w.Write([]byte(`{"status_code":"FINISHED"}`))
		case r.Method == "POST" && r.URL.Path == "/u1/media_publish":
			published = true
			w.Write([]byte(`{"id":"m9"}`))
		case r.Method == "GET" && r.URL.Path == "/m9":
			w.Write([]byte(`{"permalink":"https://www.instagram.com/reel/xyz/"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	igGraphURL = srv.URL
	defer func() { igGraphURL = "https://graph.facebook.com/v21.0" }()

	f := filepath.Join(t.TempDir(), "v.mp4")
	os.WriteFile(f, make([]byte, 1000), 0o644)
	link, err := igUpload(Settings{InstagramToken: "tok", InstagramUserID: "u1"}, f, "cap")
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://www.instagram.com/reel/xyz/" || !published || uploaded != 1000 {
		t.Fatalf("link=%q published=%v uploaded=%d", link, published, uploaded)
	}
}

func srvURL(r *http.Request) string { return "http://" + r.Host }
