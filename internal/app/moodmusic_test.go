package app

import (
	"frameforge/internal/ffx"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMoodOf(t *testing.T) {
	if moodOf("a dark secret in the night") != "mysterious" {
		t.Fatal("mysterious")
	}
	if moodOf("حرب وخطر") != "dramatic" {
		t.Fatal("arabic dramatic")
	}
	if moodOf("hello") != "calm" {
		t.Fatal("default calm")
	}
}

func TestPlanMoodSegments(t *testing.T) {
	tracks := map[string]string{"calm": "a.mp3", "sad": "b.mp3"}
	starts := []float64{0, 4, 8, 12}
	durs := []float64{4, 4, 4, 4}
	segs := planMoodSegments([]string{"calm", "calm", "sad", "sad"}, starts, durs, 16, tracks, "")
	if len(segs) != 2 || segs[0].track != "a.mp3" || segs[0].dur != 8+moodFade || segs[1].dur != 8 {
		t.Fatalf("%+v", segs)
	}
	if planMoodSegments([]string{"upbeat"}, []float64{0}, []float64{4}, 4, map[string]string{}, "") != nil {
		t.Fatal("no tracks means no bed")
	}
	// untagged mood falls back to the default track
	segs = planMoodSegments([]string{"upbeat", "sad"}, []float64{0, 5}, []float64{5, 5}, 10, tracks, "def.mp3")
	if len(segs) != 2 || segs[0].track != "def.mp3" {
		t.Fatalf("%+v", segs)
	}
}

func TestBuildMoodBed(t *testing.T) {
	st, h := newTestServer(t)
	os.MkdirAll(st.musicDir(), 0o755)
	for i, f := range []string{"calm.mp3", "sad.mp3"} {
		if err := ffx.Run("ffmpeg", "-y", "-f", "lavfi", "-i", "sine=frequency="+strconv.Itoa(300+i*300)+":duration=3", filepath.Join(st.musicDir(), f)); err != nil {
			t.Skip("ffmpeg unavailable: ", err)
		}
	}
	if r := call(h, "POST", "/api/music/mood", `{"name":"calm.mp3","mood":"calm"}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if r := call(h, "POST", "/api/music/mood", `{"name":"sad.mp3","mood":"sad"}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if r := call(h, "POST", "/api/music/mood", `{"name":"sad.mp3","mood":"nope"}`); r.Code != 400 {
		t.Fatal("bad mood must be 400")
	}
	p, _ := st.newProject("m", "x")
	p.Scenes = []*Scene{{Text: "hello", Mood: "calm", Duration: 4}, {Text: "so alone", Mood: "sad", Duration: 4}}
	if r := call(h, "POST", "/api/projects/"+p.ID+"/moods", `{"enabled":true}`); r.Code != 200 || !p.MoodMusic {
		t.Fatal("enable")
	}
	bed := st.buildMoodBed(p, st.Settings, []float64{0, 4}, []float64{4, 4}, 8)
	if !strings.HasSuffix(bed, "musicbed.m4a") {
		t.Fatalf("bed %q log %v", bed, p.Log)
	}
	d, err := ffx.ProbeDuration(bed)
	if err != nil || math.Abs(d-8) > 0.6 {
		t.Fatalf("bed duration %v %v", d, err)
	}
}
