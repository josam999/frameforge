package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupWatch(t *testing.T) (*Store, string) {
	t.Helper()
	st, _ := newTestServer(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "my clip.txt"), []byte("المشهد الأول\nالمشهد التاني"), 0o644)
	os.WriteFile(filepath.Join(dir, "empty.txt"), []byte("   "), 0o644)
	os.WriteFile(filepath.Join(dir, "notes.exe"), []byte("not a script"), 0o644)
	r := call(NewServer(st), "POST", "/api/watch/config", `{"dir":`+quote(dir)+`,"enabled":true}`)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	return st, dir
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestWatchTick(t *testing.T) {
	st, dir := setupWatch(t)
	r := call(NewServer(st), "POST", "/api/watch/scan", "")
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if !strings.Contains(r.Body.String(), `"queued":["`) {
		t.Fatalf("expected one queued id, got %s", r.Body.String())
	}
	// the real script moved to done, the empty one to failed, the exe is untouched
	if _, err := os.Stat(filepath.Join(dir, "done", "my clip.txt")); err != nil {
		t.Fatalf("script must be in done: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "failed", "empty.txt")); err != nil {
		t.Fatalf("empty file must be in failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.exe")); err != nil {
		t.Fatal("non-script files stay in place")
	}
	// project got created with the file name as its title
	st.mu.Lock()
	var found *Project
	for _, p := range st.Projects {
		if p.Title == "my clip" {
			found = p
		}
	}
	st.mu.Unlock()
	if found == nil || !strings.Contains(found.Script, "المشهد الأول") {
		t.Fatal("project missing or wrong script")
	}
}

func TestWatchDisabled(t *testing.T) {
	st, dir := setupWatch(t)
	r := call(NewServer(st), "POST", "/api/watch/config", `{"dir":`+quote(dir)+`,"enabled":false}`)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	r = call(NewServer(st), "POST", "/api/watch/scan", "")
	if strings.Contains(r.Body.String(), `"queued":["`) {
		t.Fatal("disabled watcher must not pick up files")
	}
	if _, err := os.Stat(filepath.Join(dir, "my clip.txt")); err != nil {
		t.Fatal("file must stay put while disabled")
	}
}

func TestWatchSettingsSurviveGeneralSave(t *testing.T) {
	st, dir := setupWatch(t)
	cur := call(NewServer(st), "GET", "/api/settings", "").Body.String()
	cur = strings.ReplaceAll(cur, `"watch_dir":"`+dir+`"`, `"watch_dir":""`)
	cur = strings.ReplaceAll(cur, `"watch_enabled":true`, `"watch_enabled":false`)
	if r := call(NewServer(st), "POST", "/api/settings", cur); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if st.Settings.WatchDir != dir || !st.Settings.WatchEnabled {
		t.Fatal("saving the general form wiped the watch folder")
	}
}
