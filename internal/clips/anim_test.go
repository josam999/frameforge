package clips

import (
	"strings"
	"testing"
)

func popWords() []Word {
	return []Word{
		{Text: "رأسية", Start: 1.0, End: 1.6},
		{Text: "جاهزة", Start: 1.6, End: 2.2},
		{Text: "الاتنين", Start: 2.2, End: 3.0},
		{Text: "ولا", Start: 3.0, End: 3.4},
	}
}

func dialogueLines(ass string) []string {
	var out []string
	for _, line := range strings.Split(ass, "\n") {
		if strings.HasPrefix(line, "Dialogue:") {
			out = append(out, line)
		}
	}
	return out
}

// TestASSPopOneEventPerWord is the point of the mode: every word moves on its own, so a
// chunk of four words must produce four events, not one.
func TestASSPopOneEventPerWord(t *testing.T) {
	lines := dialogueLines(ASSPop(popWords(), 0, 2))
	if len(lines) != 4 {
		t.Fatalf("expected 4 events (one per word), got %d", len(lines))
	}
	// Each event highlights exactly one word and hides the ones still to come.
	for i, line := range lines {
		if n := strings.Count(line, popIn); n != 1 {
			t.Fatalf("event %d highlights %d words, want 1: %s", i, n, line)
		}
	}
}

// TestASSPopKeepsWordsWhole checks that no override tag lands inside a word: every text
// run must be made of whole words, in order, which is what keeps Arabic joins intact.
func TestASSPopKeepsWordsWhole(t *testing.T) {
	words := popWords()
	lines := dialogueLines(ASSPop(words, 0, len(words)))
	want := make(map[string]bool, len(words))
	for _, w := range words {
		want[w.Text] = true
	}
	for i, line := range lines {
		fields := strings.Split(line, ",,")
		text := strings.ReplaceAll(fields[len(fields)-1], "\u202b", "")
		text = strings.ReplaceAll(text, "\u202c", "")
		var got []string
		for _, run := range splitTags(text) {
			for _, token := range strings.Fields(run) {
				if !want[token] {
					t.Fatalf("event %d has a fragment %q that is not a whole word: %q", i, token, text)
				}
				got = append(got, token)
			}
		}
		if len(got) != len(words) {
			t.Fatalf("event %d shows %d words, want %d: %q", i, len(got), len(words), text)
		}
		for j, w := range words {
			// Arabic lines are written last word first (see popLine).
			if got[len(got)-1-j] != w.Text {
				t.Fatalf("event %d word %d is %q, want %q", i, len(got)-1-j, got[len(got)-1-j], w.Text)
			}
		}
	}
}

// splitTags drops {...} override blocks and returns the text runs between them.
func splitTags(s string) []string {
	var out []string
	depth := 0
	cur := strings.Builder{}
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			out = append(out, t)
		}
		cur.Reset()
	}
	for _, r := range s {
		switch {
		case r == '{':
			flush()
			depth++
		case r == '}':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

// TestASSPopWrapsArabic keeps the bidi wrap: without it a line that starts with a Latin
// product name lays out left to right and reverses the Arabic words.
func TestASSPopWrapsArabic(t *testing.T) {
	words := []Word{
		{Text: "FrameForge", Start: 0, End: 0.5},
		{Text: "يأخذ", Start: 0.5, End: 1.0},
	}
	for _, line := range dialogueLines(ASSPop(words, 0, 2)) {
		if !strings.Contains(line, "\u202b") || !strings.HasSuffix(line, "\u202c") {
			t.Fatalf("arabic line is not bidi wrapped: %q", line)
		}
	}
}

// TestASSHeaderNamesTheCaptionFont keeps the style and the downloaded font in step: if the
// header asks for a family the font file does not provide, libass silently falls back.
func TestASSHeaderNamesTheCaptionFont(t *testing.T) {
	if !strings.Contains(ASSHeader, "Style: AR,"+CaptionFontFamily+",") {
		t.Fatalf("ASS style does not ask for %q", CaptionFontFamily)
	}
}

// TestASSPopRunsRightToLeft checks the direction: in an Arabic line the written order is
// reversed, so the spoken (gold) word sits further left with every event.
func TestASSPopRunsRightToLeft(t *testing.T) {
	words := popWords()
	lines := dialogueLines(ASSPop(words, 0, len(words)))
	prev := 1 << 30
	for i, line := range lines {
		pos := strings.Index(line, "\\c&H0000C8FF&")
		if pos < 0 {
			t.Fatalf("event %d has no highlighted word", i)
		}
		runs := strings.Count(line[:pos], "{\\r}")
		if i > 0 && runs >= prev {
			t.Fatalf("event %d highlight at run %d, previous %d: not moving leftward", i, runs, prev)
		}
		prev = runs
	}
}
