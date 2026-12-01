package main

import "testing"

func TestBuildSRT(t *testing.T) {
	sc := []*Scene{{Text: "one"}, {Text: "two"}}
	got := buildSRT(sc, []float64{0, 3.4}, []float64{4, 4})
	want := "1\n00:00:00,000 --> 00:00:03,400\none\n\n2\n00:00:03,400 --> 00:00:07,400\ntwo\n\n"
	if got != want {
		t.Fatalf("got %q", got)
	}
}
