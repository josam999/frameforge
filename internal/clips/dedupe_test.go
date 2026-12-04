package clips

import "testing"

func TestDedupeCollapsesLongRuns(t *testing.T) {
	in := []Word{
		{Text: "في", Start: 0, End: 0.3},
		{Text: "المشاكلة", Start: 0.4, End: 0.7},
		{Text: "المشاكلة", Start: 0.8, End: 1.1},
		{Text: "المشاكلة", Start: 1.2, End: 1.5},
		{Text: "المشاكلة", Start: 1.6, End: 1.9},
		{Text: "هذا", Start: 2.0, End: 2.3},
	}
	got := Dedupe(in)
	if len(got) != 4 {
		t.Fatalf("want 4 words, got %d: %+v", len(got), got)
	}
	if got[2].Text != "المشاكلة" || got[2].End != 1.9 {
		t.Fatalf("kept word should absorb the dropped span: %+v", got[2])
	}
	if got[3].Text != "هذا" {
		t.Fatalf("last word lost: %+v", got)
	}
}

func TestDedupeKeepsTwoRepeats(t *testing.T) {
	in := []Word{{Text: "لا", Start: 0, End: 0.2}, {Text: "لا", Start: 0.3, End: 0.5}, {Text: "بس", Start: 0.6, End: 0.8}}
	if got := Dedupe(in); len(got) != 3 {
		t.Fatalf("two repeats are real speech, want 3 words, got %d", len(got))
	}
}

func TestDedupeShortInput(t *testing.T) {
	in := []Word{{Text: "أ", Start: 0, End: 1}, {Text: "أ", Start: 1, End: 2}}
	if got := Dedupe(in); len(got) != 2 {
		t.Fatalf("want unchanged input, got %d", len(got))
	}
}
