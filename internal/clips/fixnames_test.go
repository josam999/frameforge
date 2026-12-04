package clips

import "testing"

func TestParseFixes(t *testing.T) {
	got := ParseFixes(" فرين فورج=فريم فورج , ووكلب فوج=كليب فورج ,, ")
	if len(got) != 2 {
		t.Fatalf("want 2 pairs, got %d: %+v", len(got), got)
	}
	if got[0].Heard != "فرين فورج" || got[0].Shown != "فريم فورج" {
		t.Fatalf("first pair wrong: %+v", got[0])
	}
	if ParseFixes("") != nil {
		t.Fatal("empty spec should give no pairs")
	}
}

func TestFixNamesReplacesRun(t *testing.T) {
	in := []Word{
		{Text: "فرين", Start: 10, End: 10.4},
		{Text: "فورج", Start: 10.4, End: 11.0},
		{Text: "بياخد", Start: 11.1, End: 11.5},
	}
	got := FixNames(in, []FixPair{{Heard: "فرين فورج", Shown: "فريم فورج"}})
	if len(got) != 2 {
		t.Fatalf("want the run collapsed to one word, got %+v", got)
	}
	if got[0].Text != "فريم فورج" || got[0].Start != 10 || got[0].End != 11.0 {
		t.Fatalf("replacement should keep start and take the run's end: %+v", got[0])
	}
	if got[1].Text != "بياخد" {
		t.Fatalf("following word lost: %+v", got[1])
	}
}

func TestFixNamesIgnoresPartialMatch(t *testing.T) {
	in := []Word{{Text: "فرين", Start: 0, End: 1}, {Text: "تاني", Start: 1, End: 2}}
	if got := FixNames(in, []FixPair{{Heard: "فرين فورج", Shown: "فريم فورج"}}); len(got) != 2 || got[0].Text != "فرين" {
		t.Fatalf("partial match must not rewrite: %+v", got)
	}
}
