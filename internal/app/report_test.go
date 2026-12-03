package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUsageCosts(t *testing.T) {
	u := Usage{ElevenChars: 2000, ElevenScenes: 3, GeminiCalls: 2, StockClips: 2, StockPhotos: 1, LocalTTSScenes: 1}
	lines := u.costs()
	if len(lines) != 4 {
		t.Fatalf("want 4 lines, got %d", len(lines))
	}
	if c := lines[0].Cost; c < 0.599 || c > 0.601 {
		t.Fatalf("elevenlabs cost: %v", c)
	}
	if c := lines[1].Cost; c < 0.0039 || c > 0.0041 {
		t.Fatalf("gemini cost: %v", c)
	}
	if lines[2].Cost != 0 || lines[3].Cost != 0 {
		t.Fatal("stock and local TTS are free")
	}
	if t_ := u.total(); t_ < 0.603 || t_ > 0.605 {
		t.Fatalf("total: %v", t_)
	}
	if (Usage{}).costs() != nil {
		t.Fatal("no usage means no cost lines")
	}
}

func TestReportRoute(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("r", "a")
	r := call(h, "GET", "/api/projects/"+p.ID+"/report", "")
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if !strings.Contains(r.Body.String(), `"total":0`) {
		t.Fatalf("zero usage expected, got %s", r.Body.String())
	}
	st.update(p, func() {
		u := p.use()
		u.ElevenChars, u.ElevenScenes = 1000, 2
		u.DurationSecs = 42.5
		u.Branded = true
	})
	r = call(h, "GET", "/api/projects/"+p.ID+"/report", "")
	var out struct {
		Usage struct {
			ElevenChars  int     `json:"elevenlabs_chars"`
			DurationSecs float64 `json:"duration_secs"`
			Branded      bool    `json:"branded"`
		} `json:"usage"`
		Total float64 `json:"total"`
	}
	if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Usage.ElevenChars != 1000 || out.Usage.DurationSecs != 42.5 || !out.Usage.Branded {
		t.Fatalf("%+v", out.Usage)
	}
	if out.Total < 0.29 || out.Total > 0.31 {
		t.Fatalf("total: %v", out.Total)
	}
}

func TestUsageHooks(t *testing.T) {
	st, _ := newTestServer(t)
	p, _ := st.newProject("h", "one\ntwo")
	p.Scenes = []*Scene{{Text: "one"}, {Text: "two"}}

	// no stock keys: every scene falls back to a generated color card
	for _, sc := range p.Scenes {
		st.fetchSceneAsset(p, sc)
	}
	st.mu.Lock()
	if p.use().GeneratedCards != 2 {
		st.mu.Unlock()
		t.Fatalf("cards: %+v", p.Usage)
	}
	st.mu.Unlock()

	// no voice provider: silence, nothing counted
	st.mu.Lock()
	st.Settings.FallbackVoice = false
	st.Settings.EdgeTTS = false
	st.mu.Unlock()
	st.narrateScene(p, p.Scenes[0], 0)
	st.mu.Lock()
	if p.use().ElevenChars != 0 || p.use().LocalTTSScenes != 0 {
		st.mu.Unlock()
		t.Fatal("silence must not count as a voice service")
	}
	st.mu.Unlock()
}
