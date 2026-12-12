package app

import (
	"strings"
	"testing"
)

func TestAssColor(t *testing.T) {
	if got := assColor("#FFD400", "#FFFFFF"); got != "&H0000D4FF&" {
		t.Fatalf("got %s", got)
	}
	if got := assColor("bad", "#112233"); got != "&H00332211&" {
		t.Fatalf("fallback got %s", got)
	}
}

func TestWordDurationsSumToTotal(t *testing.T) {
	d := wordDurations(strings.Fields("هذا نص تجريبي للكابشن. وهذه جملة ثانية"), 6)
	sum := 0.0
	for _, x := range d {
		if x <= 0 {
			t.Fatal("non-positive duration")
		}
		sum += x
	}
	if sum < 5.999 || sum > 6.001 {
		t.Fatalf("sum %v", sum)
	}
}

func TestBuildASSKaraoke(t *testing.T) {
	sc := []*Scene{{Text: "one two three four five", Duration: 4}, {Text: "second {scene}", Duration: 2}}
	out := buildASS(sc, []float64{0, 4.4}, []float64{4.4, 3}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "Tajawal", Color: "#FFFFFF", Highlight: "#FFD400"})
	if !strings.Contains(out, "PlayResX: 720") || !strings.Contains(out, "{\\k") {
		t.Fatalf("missing parts:\n%s", out)
	}
	if strings.Count(out, "Dialogue:") != 3 { // 5 words in pages of 3 = 2 events, plus the second scene
		t.Fatalf("expected 3 events:\n%s", out)
	}
	if strings.Contains(out, "{scene}") {
		t.Fatal("braces must be escaped")
	}
	word := buildASS(sc, []float64{0, 4.4}, []float64{4.4, 3}, capOpts{W: 720, H: 1280, Style: capWord, Font: "x"})
	if strings.Count(word, "Dialogue:") != 7 {
		t.Fatalf("word style expects one event per word:\n%s", word)
	}
}

func TestFFEscape(t *testing.T) {
	got := ffEscape("/a b/c:d,e")
	if !strings.Contains(got, "\\\\:") || !strings.Contains(got, "\\,") {
		t.Fatalf("not escaped enough: %s", got)
	}
}

// A single word wider than the caption area must be broken or shrunk, never
// drawn off the edges of the frame.
func TestFitTokenLongWord(t *testing.T) {
	long := "https://frameforge.example.com/download/export-final.mp4"
	got := fitToken(long, 70, 640)
	if got == assText(long) {
		t.Fatalf("long token was not fitted: %q", got)
	}
	if !strings.Contains(got, `\N`) && !strings.Contains(got, `\fscx`) {
		t.Fatalf("no break and no scale: %q", got)
	}
	for _, l := range strings.Split(strings.ReplaceAll(got, `\N`, "\n"), "\n") {
		l = strings.NewReplacer("{\\fscx40\\fscy40}", "", "{\\fscx", "", "\\fscy", "", "}", "").Replace(l)
		if w := tokenWidth(l, 70); w > 640 {
			t.Fatalf("line still too wide (%d): %q", w, l)
		}
	}
	// an ordinary word is left exactly as it was
	if got, want := fitToken("القايمة", 70, 640), assText("القايمة"); got != want {
		t.Fatalf("short word changed: %q want %q", got, want)
	}
	// a token with no separators is hard-broken rather than clipped
	if got := fitToken(strings.Repeat("م", 120), 70, 640); !strings.Contains(got, `\N`) {
		t.Fatalf("unbroken long Arabic token: %q", got)
	}
}

// An emoji in the script has no glyph in the caption font: it used to be drawn
// as an empty box on screen. It must be dropped, and its page with it.
func TestCaptionDropsEmoji(t *testing.T) {
	if got := stripEmoji("اختار Export 🎬 من القايمة"); got != "اختار Export  من القايمة" {
		t.Fatalf("stripEmoji = %q", got)
	}
	if got := stripEmoji("👨‍👩‍👧"); got != "" {
		t.Fatalf("joined emoji left %q", got)
	}
	scenes := []*Scene{{Text: "افتح 🎬 التطبيق", Duration: 3}}
	starts, durs := []float64{0}, []float64{3}
	ass := buildASSDir("", scenes, starts, durs, capOpts{W: 720, H: 1280, Style: capWord, Font: "Tajawal", Size: 70})
	if strings.Contains(ass, "🎬") {
		t.Fatalf("emoji still in the ASS:\n%s", ass)
	}
	if n := strings.Count(ass, "Dialogue:"); n != 2 {
		t.Fatalf("expected 2 caption pages, got %d:\n%s", n, ass)
	}
}

// A long script must say how long it will take before the wait starts, and the
// number it says has to include the part that is not local work.
func TestRenderEstimate(t *testing.T) {
	s := defaultSettings()
	s.UsePexels, s.PexelsAPIKey = false, ""
	s.UsePixabay, s.PixabayAPIKey = false, ""
	s.AIFootage, s.MiniMaxKey = false, ""
	s.PerformanceProfile = "high"
	short := []*Scene{{Text: "مصر بلد جميل جدا."}, {Text: "النيل بيعدي من وسطها."}}
	if got := renderEstimate(short, s); got != "" {
		t.Fatalf("a 2-scene render needs no warning, got %q", got)
	}
	var long []*Scene
	for i := 0; i < 90; i++ {
		long = append(long, &Scene{Text: "في الحلقة دي هنشرح خطوة بخطوة إزاي تحوّل أي فكرة عندك لفيديو كامل بالعربي من غير مونتاج."})
	}
	got := renderEstimate(long, s)
	if !strings.Contains(got, "90 مشهد") || !strings.Contains(got, "دقيقة") {
		t.Fatalf("estimate missing numbers: %q", got)
	}
	if strings.Contains(got, "%!") {
		t.Fatalf("broken format: %q", got)
	}
	// No stock keys: nothing is downloaded, and the line says so by leaving the
	// download clause out.
	if strings.Contains(got, "من النت") {
		t.Fatalf("a run with no stock keys should not mention downloads: %q", got)
	}
	_, plainLo, plainHi, fetch := estimateSeconds(long, s)
	if fetch != 0 || plainLo != plainHi {
		t.Fatalf("a run with no downloads has one time, not a range: %v %v fetch=%d", plainLo, plainHi, fetch)
	}
	// With a stock key every scene downloads, and the range has to cover that
	// time: the old line counted local work only and came in under the real run.
	s.UsePexels, s.PexelsAPIKey = true, "test-key"
	keyed := renderEstimate(long, s)
	if !strings.Contains(keyed, "90 مشهد هينزلوا لقطات من النت") {
		t.Fatalf("keyed run should say the scenes download: %q", keyed)
	}
	if strings.Contains(keyed, "على الأقل") {
		t.Fatalf("the line must give a range, not a floor: %q", keyed)
	}
	_, lo, hi, fetch := estimateSeconds(long, s)
	if fetch != 90 {
		t.Fatalf("expected 90 scenes to download, got %d", fetch)
	}
	// The upper end must reach past the local work by most of the download time,
	// and the lower end must not promise less than the local work alone.
	if hi < plainHi+0.9*90*stockSceneSecs {
		t.Fatalf("upper bound %.0f s does not cover 90 downloads on top of %.0f s", hi, plainHi)
	}
	if lo < plainHi {
		t.Fatalf("lower bound %.0f s promises less than the local work %.0f s", lo, plainHi)
	}
	// The phone profile does the same work more slowly, so it must estimate more.
	s.PerformanceProfile = "phone"
	_, _, phoneHi, _ := estimateSeconds(long, s)
	if phoneHi <= hi {
		t.Fatalf("phone profile should estimate longer: %.0f s vs %.0f s", phoneHi, hi)
	}
}
