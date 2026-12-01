package main

import "testing"

func TestSceneDur(t *testing.T) {
	cases := []struct {
		dur, length, want float64
	}{
		{1, 0, 3},
		{5, 0, 5.35},
		{5, 8, 8},
		{5, 2, 5.35},
	}
	for _, c := range cases {
		got := sceneDur(&Scene{Duration: c.dur, Length: c.length})
		if got < c.want-0.001 || got > c.want+0.001 {
			t.Errorf("dur=%v length=%v got %v want %v", c.dur, c.length, got, c.want)
		}
	}
}
