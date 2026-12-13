package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewSwitchDefaults(t *testing.T) {
	s := defaultSettings()
	if !s.MultiShot || !s.KenBurns || !s.MetaPack {
		t.Fatal("shots, zoom and post pack must default on")
	}
	if s.BulkTopics || s.MultiFormat {
		t.Fatal("topics list and extra formats must default off")
	}
}

func TestExtraShotCount(t *testing.T) {
	for d, want := range map[float64]int{2.5: 0, 4.4: 0, 4.5: 1, 7.9: 1, 8: 2, 20: 2} {
		if got := extraShotCount(d); got != want {
			t.Errorf("extraShotCount(%v)=%d want %d", d, got, want)
		}
	}
}

func TestKenBurnsFilter(t *testing.T) {
	for i := 0; i < 4; i++ {
		f := kenBurnsFilter(720, 1280, 24, 5, i)
		if !strings.Contains(f, "zoompan=") || !strings.Contains(f, "s=720x1280") || !strings.HasSuffix(f, "format=yuv420p") {
			t.Errorf("scene %d filter: %s", i, f)
		}
	}
}

func TestParseMeta(t *testing.T) {
	m, ok := parseMeta("**TITLE:** Why the sky is blue\nDESCRIPTION: Short and clear.\nTAGS: #sky, science ,  fun facts,\n")
	if !ok || m.Title != "Why the sky is blue" || len(m.Tags) != 3 || m.Tags[2] != "funfacts" {
		t.Fatalf("got %+v ok=%v", m, ok)
	}
	if _, ok := parseMeta("no structure here"); ok {
		t.Fatal("unusable text must not parse")
	}
	long := "TITLE: " + strings.Repeat("a", 300) + "\nDESCRIPTION: d\nTAGS: " + strings.Repeat("x,", 40)
	m, _ = parseMeta(long)
	if len([]rune(m.Title)) > 100 || len(m.Tags) > 10 {
		t.Fatal("limits not applied")
	}
}

func TestFallbackMeta(t *testing.T) {
	m := fallbackMeta(" Title ", "one two three", []*Scene{{Keywords: "ocean wave"}, {Keywords: "ocean sky"}})
	if m.Title != "Title" || m.Description != "one two three" || len(m.Tags) != 3 {
		t.Fatalf("%+v", m)
	}
}

func TestBulkSwitchOffRefuses(t *testing.T) {
	_, h := newTestServer(t)
	rec := call(h, "POST", "/api/bulk/topics", `{"topics":["a"]}`)
	if rec.Code != 403 {
		t.Fatalf("status %d, want 403 while the switch is off", rec.Code)
	}
}

func TestBulkRunsAndLimits(t *testing.T) {
	st, h := newTestServer(t)
	st.mu.Lock()
	st.Settings.BulkTopics = true
	st.Settings.UseGemini = false
	st.mu.Unlock()
	rec := call(h, "POST", "/api/bulk/topics", `{"topics":[]}`)
	if rec.Code != 400 {
		t.Fatalf("empty list: %d", rec.Code)
	}
	if !st.startBulk([]string{"first idea", "second idea"}, "en", time.Millisecond) {
		t.Fatal("did not start")
	}
	if st.startBulk([]string{"x"}, "", time.Millisecond) {
		t.Fatal("second batch must be refused while one runs")
	}
	for i := 0; i < 200; i++ {
		st.bulk.mu.Lock()
		running := st.bulk.Running
		st.bulk.mu.Unlock()
		if !running {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	var s struct {
		Running bool
		Done    int
		Queued  []string
		Failed  []string
	}
	rec = call(h, "GET", "/api/bulk/status", "")
	json.Unmarshal(rec.Body.Bytes(), &s)
	if s.Running || s.Done != 2 || len(s.Queued) != 2 || len(s.Failed) != 0 {
		t.Fatalf("status %+v", s)
	}
}

func TestVariantCopiesFilesAndNeverRecurses(t *testing.T) {
	// no worker: a queued variant would start rendering into the temp dir while
	// the test is still reading it
	st := idleStore(t)
	p, _ := st.newProject("t", "a")
	p.Scenes = []*Scene{{Text: "a", Media: "media_x.mp4", MediaKind: "video", Extra: []string{"media_x_x1.mp4"}}}
	for _, n := range []string{"media_x.mp4", "media_x_x1.mp4", "narr_000.mp3", "narr_000.mp3.key", "output.mp4"} {
		os.WriteFile(filepath.Join(p.dir, n), []byte(n), 0o644)
	}
	st.makeVariants(p)
	n := 0
	for _, o := range st.Projects {
		if !o.Variant {
			continue
		}
		n++
		if o.Style == nil || o.Style.Orientation == "vertical" {
			t.Errorf("variant keeps the original format: %+v", o.Style)
		}
		for _, f := range []string{"media_x.mp4", "media_x_x1.mp4", "narr_000.mp3", "narr_000.mp3.key"} {
			if _, err := os.Stat(filepath.Join(o.dir, f)); err != nil {
				t.Errorf("variant misses %s", f)
			}
		}
		if _, err := os.Stat(filepath.Join(o.dir, "output.mp4")); err == nil {
			t.Error("the finished video must not be copied")
		}
		if len(o.Scenes) != 1 || len(o.Scenes[0].Extra) != 1 {
			t.Error("scenes not copied")
		}
	}
	if n != 2 {
		t.Fatalf("%d variants, want 2 (16:9 and 1:1)", n)
	}
}
