package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Karaoke captions must follow the free voice's measured timings when the
// sidecar exists, and fall back to the estimate when it does not.
func TestRealWordDurations(t *testing.T) {
	dir := t.TempDir()
	sidecar := `[{"t":"one","s":0.1,"d":0.5},{"t":"two","s":0.6,"d":0.4},{"t":"three","s":1.0,"d":0.7}]`
	os.WriteFile(filepath.Join(dir, "w.json"), []byte(sidecar), 0o644)

	sc := &Scene{Text: "one two three", words: "w.json"}
	d, ok := realWordDurations(dir, sc, 3)
	if !ok {
		t.Fatal("expected real timings to load")
	}
	want := []float64{0.5, 0.4, 0.7}
	for i := range want {
		if d[i] < want[i]-0.001 || d[i] > want[i]+0.001 {
			t.Fatalf("word %d: got %v want %v", i, d, want)
		}
	}

	// count mismatch -> estimate
	if _, ok := realWordDurations(dir, sc, 2); ok {
		t.Fatal("mismatched word count must not use the sidecar")
	}
	// missing sidecar -> estimate
	if _, ok := realWordDurations(dir, &Scene{Text: "a b"}, 2); ok {
		t.Fatal("missing sidecar must not be used")
	}

	// karaoke \k values follow the real timings
	out := buildASSDir(dir, []*Scene{sc}, []float64{0}, []float64{2}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	if !strings.Contains(out, `{\k50}one`) || !strings.Contains(out, `{\k40}two`) || !strings.Contains(out, `{\k70}three`) {
		t.Fatalf("karaoke does not follow real timings:\n%s", out)
	}
	// word style places each word at its real time
	out = buildASSDir(dir, []*Scene{sc}, []float64{0}, []float64{2}, capOpts{W: 720, H: 1280, Style: capWord, Font: "x"})
	if !strings.Contains(out, "0:00:00.00,0:00:00.50") || !strings.Contains(out, "0:00:00.90,0:00:01.60") {
		t.Fatalf("word captions do not follow real timings:\n%s", out)
	}
}

// libass sweeps \k karaoke left-to-right in pixels and reorders Arabic
// karaoke lines inconsistently, so Arabic karaoke must be one exactly-timed
// word per event instead of a swept line. English keeps the sweep.
func TestArabicKaraokeIsPerWord(t *testing.T) {
	dir := t.TempDir()
	sidecar := `[{"t":"صباح","s":0.1,"d":0.5},{"t":"الخير","s":0.6,"d":0.4},{"t":"يا","s":1.0,"d":0.16}]`
	os.WriteFile(filepath.Join(dir, "w.json"), []byte(sidecar), 0o644)
	sc := &Scene{Text: "صباح الخير يا", words: "w.json"}
	out := buildASSDir(dir, []*Scene{sc}, []float64{0}, []float64{2}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	if strings.Contains(out, `{\k`) {
		t.Fatalf("Arabic karaoke must not use the sweep:\n%s", out)
	}
	if !strings.Contains(out, "0:00:00.00,0:00:00.50") || !strings.Contains(out, "0:00:00.50,0:00:00.90") || !strings.Contains(out, "0:00:00.90,0:00:01.06") {
		t.Fatalf("per-word events do not follow real timings:\n%s", out)
	}

	// English karaoke keeps the sweep
	scEN := &Scene{Text: "good morning world"}
	out = buildASSDir(dir, []*Scene{scEN}, []float64{0}, []float64{2}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	if !strings.Contains(out, `{\k`) {
		t.Fatalf("English karaoke should keep the sweep:\n%s", out)
	}

	// estimate path (no sidecar) is per-word for Arabic too
	out = buildASSDir(dir, []*Scene{{Text: "صباح الخير يا"}}, []float64{0}, []float64{2}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	if strings.Contains(out, `{\k`) {
		t.Fatalf("estimated Arabic karaoke must not use the sweep:\n%s", out)
	}
}

// Displayed captions drop surrounding punctuation (dots, Arabic ، ؛ ؟) in
// every style. Timing keeps the original words untouched.
func TestCaptionsStripPunctuation(t *testing.T) {
	dir := t.TempDir()
	sc := &Scene{Text: "ابدأ النهاردة، مش بكرة."}
	out := buildASSDir(dir, []*Scene{sc}, []float64{0}, []float64{3}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	for _, bad := range []string{"بكرة.", "النهاردة،"} {
		if strings.Contains(out, bad) {
			t.Fatalf("punctuation left in Arabic per-word captions (%q):\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "بكرة") || !strings.Contains(out, "النهاردة") {
		t.Fatalf("words missing after stripping:\n%s", out)
	}

	// English sweep strips too
	out = buildASSDir(dir, []*Scene{{Text: "step by step."}}, []float64{0}, []float64{3}, capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "x"})
	if strings.Contains(out, "step.") {
		t.Fatalf("punctuation left in English sweep:\n%s", out)
	}

	// box style strips mid-line punctuation, not just the line ends
	out = buildASSDir(dir, []*Scene{sc}, []float64{0}, []float64{3}, capOpts{W: 720, H: 1280, Style: capBox, Font: "x"})
	if strings.Contains(out, "النهاردة،") || strings.Contains(out, "بكرة.") {
		t.Fatalf("punctuation left in box style:\n%s", out)
	}
}
