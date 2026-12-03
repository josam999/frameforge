package app

import (
	"fmt"
	"frameforge/internal/ffx"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHashKeyAndSidecar(t *testing.T) {
	if hashKey("a", 1) == hashKey("a", 2) || hashKey("a", 1) != hashKey("a", 1) {
		t.Fatal("hashKey must be stable and sensitive")
	}
	f := filepath.Join(t.TempDir(), "x.bin")
	if keyMatches(f, "k") {
		t.Fatal("missing file must not match")
	}
	os.WriteFile(f, []byte("data"), 0o644)
	if keyMatches(f, "k") {
		t.Fatal("file without a key must not match")
	}
	writeKey(f, "k")
	if !keyMatches(f, "k") || keyMatches(f, "other") {
		t.Fatal("key must match exactly")
	}
	os.WriteFile(f, nil, 0o644)
	if keyMatches(f, "k") {
		t.Fatal("an empty file is never valid")
	}
}

func TestProgressPercent(t *testing.T) {
	p := &Project{}
	p.resetProgress()
	if p.percent() != 0 {
		t.Fatal("fresh run is 0%")
	}
	p.Progress["planning"].State = "skipped"
	p.Progress["assets"].State = "done"
	sp := p.Progress["clips"]
	sp.State, sp.Pct = "active", 50
	got := p.percent() // 5+10+12 of 100
	if got != 27 {
		t.Fatalf("percent %d", got)
	}
	p.markActive("stopped")
	if p.Progress["clips"].State != "stopped" {
		t.Fatal("markActive")
	}
	if len(p.stageViews()) != len(stageOrder) {
		t.Fatal("stage views must list every stage in order")
	}
}

// stagedProject builds a project with n image scenes and no API keys.
func stagedProject(t *testing.T, st *Store, n int) *Project {
	t.Helper()
	if err := ffx.Run("ffmpeg", "-version"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	st.mu.Lock()
	st.Settings.FallbackVoice = false // no voice provider: timed silence, fully offline
	st.Settings.EdgeTTS = false
	st.Settings.PerformanceProfile = "phone"
	st.Settings.CaptionsEnabled = false
	st.Settings.SfxEnabled = false
	saveSettings(st.dir, st.Settings) // a reopened store must see the same settings
	st.mu.Unlock()
	p, _ := st.newProject("staged", "x")
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("m%d.png", i)
		col := []string{"red", "green", "blue", "orange"}[i%4]
		if err := ffx.Run("ffmpeg", "-y", "-f", "lavfi", "-i", "color=c="+col+":s=320x240:d=1", "-frames:v", "1", filepath.Join(p.dir, name)); err != nil {
			t.Fatal(err)
		}
		p.Scenes = append(p.Scenes, &Scene{Text: fmt.Sprintf("scene number %d says a short line", i+1), Media: name, MediaKind: "image"})
	}
	return p
}

func countLog(p *Project, sub string) int {
	n := 0
	for _, l := range p.Log {
		if strings.Contains(l, sub) {
			n++
		}
	}
	return n
}

func TestStagedRenderResumeAndReuse(t *testing.T) {
	st, _ := newTestServer(t)
	p := stagedProject(t, st, 3)
	run := func() {
		st.runPipeline(p)
		if p.Status != "done" {
			t.Fatalf("status %s err %s log %v", p.Status, p.Error, p.Log)
		}
	}
	run()
	if countLog(p, "rendered scene") != 3 || countLog(p, "reused from cache") != 0 {
		t.Fatalf("cold run should render 3 scenes: %v", p.Log)
	}
	out := filepath.Join(p.dir, "output.mp4")
	fi1, _ := os.Stat(out)

	// nothing changed: every stage comes from the cache and the output is untouched
	p.Log = nil
	run()
	if countLog(p, "rendered scene") != 0 || countLog(p, "reused from cache") != 4 {
		t.Fatalf("rerun must reuse all stages: %v", p.Log)
	}
	if fi2, _ := os.Stat(out); !fi2.ModTime().Equal(fi1.ModTime()) {
		t.Fatal("output must not be rewritten when nothing changed")
	}
	if sp := p.Progress["voice"]; sp.Reused != 3 || sp.State != "done" {
		t.Fatalf("narration should come from cache: %+v", sp)
	}

	// edit one scene: only that clip and its narration are made again
	p.Log = nil
	p.Scenes[1].Text = "this middle scene was edited by the user"
	run()
	if countLog(p, "rendered scene") != 1 || countLog(p, "scene 2/3") != 1 || countLog(p, "reused from cache") < 2 {
		t.Fatalf("edit must re-render only scene 2: %v", p.Log)
	}
	if sp := p.Progress["clips"]; sp.Reused != 2 || sp.Total != 3 {
		t.Fatalf("clips progress %+v", sp)
	}
	if sp := p.Progress["voice"]; sp.Reused != 2 {
		t.Fatalf("voice progress %+v", sp)
	}

	// a run killed after two clips: reopen the store, the clips are still there and get reused
	os.Remove(out)
	os.Remove(keyPath(out))
	os.Remove(filepath.Join(p.dir, "clip_002.mp4"))
	os.Remove(keyPath(filepath.Join(p.dir, "clip_002.mp4")))
	st.mu.Lock()
	p.Status = "rendering"
	p.Progress["mix"].State = "active"
	st.saveProjectLocked(p)
	st.mu.Unlock()
	st2, err := OpenStore(st.dir)
	if err != nil {
		t.Fatal(err)
	}
	p2 := st2.Projects[p.ID]
	if p2.Status != "draft" || p2.Progress["mix"].State != "stopped" {
		t.Fatalf("interrupted run must become draft with a stopped stage: %s %+v", p2.Status, p2.Progress["mix"])
	}
	p2.Log = nil
	st2.runPipeline(p2)
	if p2.Status != "done" {
		t.Fatalf("resume failed: %s %s", p2.Status, p2.Error)
	}
	if countLog(p2, "rendered scene") != 1 || countLog(p2, "rendered scene 3/3") != 1 {
		t.Fatalf("resume must redo only the missing clip: %v", p2.Log)
	}
}

func TestStagedRenderBrandingByStreamCopy(t *testing.T) {
	st, _ := newTestServer(t)
	p := stagedProject(t, st, 2)
	os.MkdirAll(st.brandDir(), 0o755)
	mk := func(name string, args ...string) {
		if err := ffx.Run("ffmpeg", append(append([]string{"-y"}, args...), filepath.Join(st.brandDir(), name))...); err != nil {
			t.Fatal(err)
		}
	}
	mk("logo.png", "-f", "lavfi", "-i", "color=c=red:s=100x100:d=1", "-frames:v", "1")
	mk("intro.png", "-f", "lavfi", "-i", "color=c=white:s=200x200:d=1", "-frames:v", "1")
	b := defaultBrand()
	b.Logo, b.Intro = "logo.png", "intro.png"
	b.ImageSecs = 2
	if err := st.saveBrand(b); err != nil {
		t.Fatal(err)
	}
	st.runPipeline(p)
	if p.Status != "done" {
		t.Fatalf("%s %s %v", p.Status, p.Error, p.Log)
	}
	if countLog(p, "branding applied") != 1 || countLog(p, "re-encoding the branding") != 0 {
		t.Fatalf("branding should join by stream copy: %v", p.Log)
	}
	out := filepath.Join(p.dir, "output.mp4")
	main := filepath.Join(p.dir, "main.mp4")
	od, _ := ffx.ProbeDuration(out)
	md, _ := ffx.ProbeDuration(main)
	if math.Abs(od-(md+2)) > 0.5 {
		t.Fatalf("output %.2fs should be main %.2fs plus a 2s intro", od, md)
	}
	if o, err := ffx.RunOut("ffmpeg", "-v", "error", "-i", out, "-f", "null", "-"); err != nil || strings.TrimSpace(o) != "" {
		t.Fatalf("joined video must decode cleanly: %v %q", err, o)
	}
	srt, _ := os.ReadFile(filepath.Join(p.dir, p.Subtitles))
	if !strings.Contains(string(srt), "00:00:02,") {
		t.Fatalf("subtitles must be shifted by the intro: %s", srt)
	}

	// second run reuses everything, the SRT is shifted again
	p.Log = nil
	st.runPipeline(p)
	if countLog(p, "branding: reused from cache") != 1 || countLog(p, "main video: reused") != 1 {
		t.Fatalf("branding must be cached: %v", p.Log)
	}
	srt, _ = os.ReadFile(filepath.Join(p.dir, p.Subtitles))
	if !strings.Contains(string(srt), "00:00:02,") {
		t.Fatalf("shift lost on a cached run: %s", srt)
	}

	// brand off for this project: plain video without intro
	p.BrandOff = true
	st.runPipeline(p)
	if d, _ := ffx.ProbeDuration(out); math.Abs(d-(md)) > 0.6 {
		t.Fatalf("brand off should drop the intro, got %.2fs", d)
	}
}

func TestHardwareEncoderFallsBackToSoftware(t *testing.T) {
	st, _ := newTestServer(t)
	p := stagedProject(t, st, 2)
	st.mu.Lock()
	st.Settings.HWEncode = true
	st.mu.Unlock()
	st.hw.force = &encoder{name: "h264_broken", hw: true, build: func(crf int, _ string) []string {
		return []string{"-c:v", "no_such_encoder_xyz"}
	}}
	st.runPipeline(p)
	if p.Status != "done" {
		t.Fatalf("must fall back to software: %s %s", p.Status, p.Error)
	}
	if countLog(p, "hardware encoder h264_broken failed") == 0 || !st.hw.failed {
		t.Fatalf("fallback must be logged and remembered: %v", p.Log)
	}
	if st.activeEncoder(st.Settings).name != "libx264" {
		t.Fatal("after a failure the run stays on software")
	}
}

func TestEncoderOffByDefaultAndStatusEndpoint(t *testing.T) {
	st, h := newTestServer(t)
	if st.activeEncoder(st.Settings).hw {
		t.Fatal("hardware encoding must be opt-in")
	}
	r := call(h, "GET", "/api/encoders", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"note"`) || !strings.Contains(r.Body.String(), `"enabled":false`) {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	r = call(h, "POST", "/api/encoders/test", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"tested":true`) {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
}
