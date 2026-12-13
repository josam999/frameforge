package app

import (
	"strings"
	"testing"
)

// A partial settings save must not reset the fields it did not send.
func TestPartialSettingsSaveKeepsTheRest(t *testing.T) {
	st, h := newTestServer(t)
	st.mu.Lock()
	st.Settings.PexelsAPIKey = "px-key-1"
	st.Settings.UsePixabay = true
	st.Settings.ElevenLabsVoiceID = "abc123xyz"
	st.Settings.MusicVolume = 0.4
	st.mu.Unlock()

	if r := call(h, "POST", "/api/settings", `{"performance_profile":"phone"}`); r.Code != 200 {
		t.Fatalf("save failed: %d %s", r.Code, r.Body.String())
	}
	s := st.Settings
	if s.PerformanceProfile != "phone" {
		t.Fatalf("the sent field was not applied: %q", s.PerformanceProfile)
	}
	if s.PexelsAPIKey != "px-key-1" || !s.UsePixabay || s.ElevenLabsVoiceID != "abc123xyz" || s.MusicVolume != 0.4 {
		t.Fatalf("a partial save changed settings it never sent: %+v", s)
	}
}

// A masked key sent back from the form keeps the stored key.
func TestMaskedKeySurvivesPartialSave(t *testing.T) {
	st, h := newTestServer(t)
	st.mu.Lock()
	st.Settings.GeminiAPIKey = "AIzaREALKEY1234"
	st.mu.Unlock()
	if r := call(h, "POST", "/api/settings", `{"gemini_api_key":"••••1234","caption_style":"box"}`); r.Code != 200 {
		t.Fatalf("save failed: %s", r.Body.String())
	}
	if st.Settings.GeminiAPIKey != "AIzaREALKEY1234" {
		t.Fatalf("the masked key wiped the real one: %q", st.Settings.GeminiAPIKey)
	}
	if st.Settings.CaptionStyle != "box" {
		t.Fatalf("caption style not applied: %q", st.Settings.CaptionStyle)
	}
}

// An Arabic script must get the Arabic voice even when the project has no
// language set; an English voice answers Arabic text with an empty turn.
func TestEdgeVoiceFollowsTheScript(t *testing.T) {
	s := defaultSettings()
	if got := edgeVoiceFor(s, ttsLang("مصر بلد جميل", "")); got != "ar-EG-SalmaNeural" {
		t.Fatalf("Arabic script got voice %q", got)
	}
	if got := edgeVoiceFor(s, ttsLang("hello there", "")); got != "en-US-AndrewNeural" {
		t.Fatalf("English script got voice %q", got)
	}
	if got := edgeVoiceFor(s, ttsLang("مصر بلد جميل", "en")); got != "en-US-AndrewNeural" {
		t.Fatalf("an explicit language must win, got %q", got)
	}
	if got := edgeVoiceFor(Settings{EdgeVoice: "ar-EG-ShakirNeural"}, "ar"); got != "ar-EG-ShakirNeural" {
		t.Fatalf("the setting must win, got %q", got)
	}
}

// Without Gemini a paragraph still becomes one scene per sentence.
func TestPlanByLinesSplitsSentences(t *testing.T) {
	p := &Project{Script: "first sentence here. second one is here. third one as well."}
	if err := planByLines(p, false); err != nil {
		t.Fatal(err)
	}
	if len(p.Scenes) != 3 {
		t.Fatalf("want 3 scenes, got %d: %+v", len(p.Scenes), p.Scenes)
	}
	if !strings.HasPrefix(p.Scenes[1].Text, "second one") {
		t.Fatalf("scenes do not follow the sentences: %+v", p.Scenes)
	}
}

// One line per scene is still honoured when the lines are single sentences.
func TestPlanByLinesKeepsLines(t *testing.T) {
	p := &Project{Script: "سطر أول\nسطر تاني\nسطر تالت"}
	if err := planByLines(p, false); err != nil {
		t.Fatal(err)
	}
	if len(p.Scenes) != 3 {
		t.Fatalf("want 3 scenes, got %d", len(p.Scenes))
	}
}

// The Arabic karaoke fallback paints the caption colour, not the highlight.
func TestKaraokeArabicUsesCaptionColour(t *testing.T) {
	sc := []*Scene{{Text: "كلمة تانية", Duration: 2}}
	o := capOpts{W: 720, H: 1280, Style: capKaraoke, Color: "#FFFFFF", Highlight: "#FFD400", Configured: true}
	ass := buildASS(sc, []float64{0}, []float64{2}, o)
	if strings.Contains(ass, "{\\1c&H0000D4FF&}") {
		t.Fatalf("karaoke words are painted in the highlight colour:\n%s", ass)
	}
	if !strings.Contains(ass, "{\\1c&H00FFFFFF&}") {
		t.Fatalf("karaoke words do not use the caption colour:\n%s", ass)
	}
}
