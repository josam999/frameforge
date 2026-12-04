package clips

import "testing"

func words(spec [][2]float64) []Word {
	out := make([]Word, 0, len(spec))
	for _, s := range spec {
		out = append(out, Word{Text: "w", Start: s[0], End: s[1]})
	}
	return out
}

// TestSegmentRespectsBounds checks that every candidate window lands between min and max.
// This is the bug that let a 14.7 s clip through a 20 s floor.
func TestSegmentRespectsBounds(t *testing.T) {
	const min, max, gap = 20.0, 45.0, 0.55

	// Three dense runs separated by long pauses: 12 s, 18 s, 9 s of speech.
	var spec [][2]float64
	start := 0.0
	for _, run := range []float64{12, 18, 9} {
		for d := 0.0; d < run; d += 0.5 {
			spec = append(spec, [2]float64{start + d, start + d + 0.4})
		}
		start += run + 2.0 // a 2 s pause, longer than gap
	}
	got := Segment(words(spec), min, max, gap)
	for _, c := range got {
		if c.Duration() < min || c.Duration() > max {
			t.Fatalf("clip %v-%v has duration %.2f, outside [%.0f, %.0f]", c.Start, c.End, c.Duration(), min, max)
		}
	}
}

// TestSegmentPacksShortRuns checks that short runs are joined into a long-enough window
// instead of being dropped or emitted alone.
func TestSegmentPacksShortRuns(t *testing.T) {
	const min, max, gap = 20.0, 45.0, 0.55
	var spec [][2]float64
	start := 0.0
	for i := 0; i < 6; i++ { // six 5 s runs separated by 1 s pauses
		for d := 0.0; d < 5; d += 0.5 {
			spec = append(spec, [2]float64{start + d, start + d + 0.4})
		}
		start += 6.0
	}
	got := Segment(words(spec), min, max, gap)
	if len(got) == 0 {
		t.Fatal("expected at least one clip from six 5 s runs")
	}
	for _, c := range got {
		if c.Duration() < min {
			t.Fatalf("clip duration %.2f below min %.0f", c.Duration(), min)
		}
	}
}

func TestPickNoOverlap(t *testing.T) {
	cands := []Clip{
		{Start: 0, End: 30, Score: 0.9},
		{Start: 20, End: 50, Score: 0.8},
		{Start: 60, End: 90, Score: 0.7},
	}
	got := Pick(cands, 2)
	if len(got) != 2 {
		t.Fatalf("expected 2 clips, got %d", len(got))
	}
	for i := 0; i < len(got); i++ {
		for j := i + 1; j < len(got); j++ {
			if got[i].Start < got[j].End && got[i].End > got[j].Start {
				t.Fatalf("clips overlap: %v-%v and %v-%v", got[i].Start, got[i].End, got[j].Start, got[j].End)
			}
		}
	}
}
