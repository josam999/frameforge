package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) (*Store, http.Handler) {
	st, err := openStore(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	return st, NewServer(st)
}

// idleStore is a store whose queue has no worker, so a test can look at what a
// feature queued without a render starting (and writing files) underneath it.
func idleStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Store{dir: dir, Settings: defaultSettings(), Projects: map[string]*Project{}, queue: make(chan *Project, queueSize)}
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSceneEditing(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "a\nb\nc")
	p.Scenes = []*Scene{{Text: "a"}, {Text: "b"}, {Text: "c"}}
	base := "/api/projects/" + p.ID

	if r := call(h, "POST", base+"/scenes/0/move", `{"dir":1}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if p.Scenes[0].Text != "b" || p.Scenes[1].Text != "a" {
		t.Fatalf("move failed: %v %v", p.Scenes[0].Text, p.Scenes[1].Text)
	}
	if r := call(h, "POST", base+"/scenes/2/move", `{"dir":1}`); r.Code != 400 {
		t.Fatalf("moving past the end must fail, got %d", r.Code)
	}
	if r := call(h, "POST", base+"/scenes", `{"text":"new","after":0}`); r.Code != 200 || p.Scenes[1].Text != "new" {
		t.Fatalf("insert failed: %d", r.Code)
	}
	if r := call(h, "DELETE", base+"/scenes/1", ""); r.Code != 200 || len(p.Scenes) != 3 {
		t.Fatalf("delete failed: %d %d", r.Code, len(p.Scenes))
	}
	st.mu.Lock()
	p.Status = "rendering"
	st.mu.Unlock()
	if r := call(h, "POST", base+"/scenes/0/text", `{"text":"x"}`); r.Code != 409 {
		t.Fatalf("editing a running project must be 409, got %d", r.Code)
	}
	if r := call(h, "DELETE", base, ""); r.Code != 409 {
		t.Fatalf("deleting a running project must be 409, got %d", r.Code)
	}
	if r := call(h, "POST", base+"/cancel", ""); r.Code != 200 || !p.cancelReq {
		t.Fatal("cancel request not recorded")
	}
}

func TestSettingsKeysNeverSentInClear(t *testing.T) {
	st, h := newTestServer(t)
	st.Settings.PexelsAPIKey = "supersecretkey9999"
	r := call(h, "GET", "/api/settings", "")
	if strings.Contains(r.Body.String(), "supersecret") {
		t.Fatal("key leaked in GET /api/settings")
	}
	// saving the masked value back must not wipe the key
	call(h, "POST", "/api/settings", r.Body.String())
	if st.Settings.PexelsAPIKey != "supersecretkey9999" {
		t.Fatalf("key wiped: %q", st.Settings.PexelsAPIKey)
	}
}

func TestDeleteProject(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "a")
	if r := call(h, "DELETE", "/api/projects/"+p.ID, ""); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if _, ok := st.Projects[p.ID]; ok {
		t.Fatal("project still listed")
	}
}
