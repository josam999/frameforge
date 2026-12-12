package app

import (
	"strings"
	"testing"
)

func TestBuildSRT(t *testing.T) {
	sc := []*Scene{{Text: "one", Duration: 3.4}, {Text: "two", Duration: 4}}
	got := buildSRT(sc, []float64{0, 3.4}, []float64{4, 4})
	want := "1\n00:00:00,000 --> 00:00:03,400\none\n\n2\n00:00:03,400 --> 00:00:07,400\ntwo\n\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}

// A scene with more than one sentence becomes more than one cue, so the
// subtitle follows the speech instead of covering the whole scene.
func TestBuildSRTSplitsSentences(t *testing.T) {
	sc := []*Scene{{Text: "first line. second line here.", Duration: 4}}
	got := buildSRT(sc, []float64{0}, []float64{4})
	if n := strings.Count(got, "-->"); n != 2 {
		t.Fatalf("want 2 cues, got %d:\n%s", n, got)
	}
	if !strings.Contains(got, "first line.") || !strings.Contains(got, "second line here.") {
		t.Fatalf("cues do not follow the sentences:\n%s", got)
	}
	// cues must not overlap and must stay inside the scene
	if !strings.HasPrefix(got, "1\n00:00:00,000 --> ") {
		t.Fatalf("the first cue must start at 0:\n%s", got)
	}
	if !strings.Contains(got, "--> 00:00:04,000") {
		t.Fatalf("the last cue must end where the narration ends:\n%s", got)
	}
}

// A long sentence is cut at a word boundary instead of becoming one cue.
func TestBuildSRTLongSentence(t *testing.T) {
	long := "one two three four five six seven eight nine ten eleven twelve"
	sc := []*Scene{{Text: long, Duration: 8}}
	got := buildSRT(sc, []float64{0}, []float64{8})
	if n := strings.Count(got, "-->"); n < 2 {
		t.Fatalf("want the long sentence split, got %d cue(s):\n%s", n, got)
	}
}
