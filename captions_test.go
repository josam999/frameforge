package main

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
