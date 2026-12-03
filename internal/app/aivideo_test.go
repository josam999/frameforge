package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// MiniMax flow: create a task, poll until Success, then fetch the file's
// download link. Tested against a mock; the real API is untested (no key).
func TestMinimaxVideoFlow(t *testing.T) {
	var step int
	aiPollEvery, igPollEvery = time.Millisecond, time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("missing auth header")
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/gen":
			w.Write([]byte(`{"task_id":"t1"}`))
		case r.Method == "GET" && r.URL.Path == "/query":
			step++
			if step < 2 {
				w.Write([]byte(`{"status":"Processing"}`))
			} else {
				w.Write([]byte(`{"status":"Success","file_id":42}`))
			}
		case r.Method == "GET" && r.URL.Path == "/file":
			if r.URL.Query().Get("file_id") != "42" {
				t.Errorf("file_id=%s", r.URL.Query().Get("file_id"))
			}
			w.Write([]byte(`{"file":{"download_url":"https://cdn.example/clip.mp4"}}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	minimaxGenURL, minimaxQueryURL, minimaxFileURL = srv.URL+"/gen", srv.URL+"/query", srv.URL+"/file"
	defer func() { // not parallel: these are package vars
		minimaxGenURL = "https://api.minimaxi.com/v1/video_generation"
		minimaxQueryURL = "https://api.minimaxi.com/v1/query/video_generation"
		minimaxFileURL = "https://api.minimaxi.com/v1/files/retrieve"
	}()

	start := time.Now()
	u, err := minimaxVideo("a boat on the sea", "k", "T2V-01")
	if err != nil || u != "https://cdn.example/clip.mp4" {
		t.Fatalf("u=%q err=%v", u, err)
	}
	fmt.Printf("mock generation took %v\n", time.Since(start))
}

func TestAIFootageConfigured(t *testing.T) {
	if aiFootageConfigured(Settings{}) {
		t.Fatal("off by default")
	}
	if !aiFootageConfigured(Settings{AIFootage: true, MiniMaxKey: "k"}) {
		t.Fatal("configured")
	}
	s := Settings{}
	s.normalize()
	if s.MiniMaxModel != "T2V-01" {
		t.Fatalf("default model: %q", s.MiniMaxModel)
	}
}
