// Package clips turns a long recording into short vertical clips with word-level captions.
package clips

import (
	"math"
	"sort"
)

// Word is one transcribed word with its timing in seconds on the source timeline.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Clip is a candidate moment: a contiguous run of words.
type Clip struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Words []Word  `json:"words"`
	Score float64 `json:"score"`
}

// Duration is the clip length in seconds.
func (c Clip) Duration() float64 { return c.End - c.Start }

// WPS is words per second, used as a rough speech-density signal.
func (c Clip) WPS() float64 {
	if d := c.Duration(); d > 0 {
		return float64(len(c.Words)) / d
	}
	return 0
}

// Text joins the clip's words into one line.
func (c Clip) Text() string {
	out := ""
	for i, w := range c.Words {
		if i > 0 {
			out += " "
		}
		out += w.Text
	}
	return out
}

// Segment splits the word stream at pauses of at least gap seconds, then packs the
// resulting runs into windows whose length lands between min and max seconds.
func Segment(words []Word, min, max, gap float64) []Clip {
	if len(words) == 0 {
		return nil
	}
	var groups [][]Word
	cur := []Word{words[0]}
	for i := 1; i < len(words); i++ {
		if words[i].Start-words[i-1].End >= gap {
			groups = append(groups, cur)
			cur = []Word{words[i]}
			continue
		}
		cur = append(cur, words[i])
	}
	groups = append(groups, cur)

	var windows [][]Word
	var buf []Word
	for _, g := range groups {
		if len(buf) > 0 && g[len(g)-1].End-buf[0].Start > max {
			windows = append(windows, buf)
			buf = nil
		}
		buf = append(buf, g...)
		if d := g[len(g)-1].End - g[0].Start; d >= min && len(g) >= 2 {
			windows = append(windows, buf)
			buf = nil
		}
	}
	if len(buf) > 0 && buf[len(buf)-1].End-buf[0].Start >= min*0.6 {
		windows = append(windows, buf)
	}

	var out []Clip
	for _, w := range windows {
		start, end := w[0].Start, w[len(w)-1].End
		d := end - start
		if d < min*0.6 || d > max {
			continue
		}
		c := Clip{Start: start, End: end, Words: w}
		c.Score = score(c)
		out = append(out, c)
	}
	return out
}

// score rewards dense speech and lengths near 30 seconds. It is a placeholder for a
// smarter moment picker; it exists so the pipeline can be measured end to end.
func score(c Clip) float64 {
	d := c.Duration()
	density := math.Min(c.WPS()/3.0, 1.4)
	length := math.Max(1-math.Abs(d-30.0)/30.0, 0)
	return math.Round((0.6*density+0.4*length)*1000) / 1000
}

// Pick returns up to n non-overlapping clips, best score first.
func Pick(candidates []Clip, n int) []Clip {
	sorted := make([]Clip, len(candidates))
	copy(sorted, candidates)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Score > sorted[j].Score })

	var picked []Clip
	for _, c := range sorted {
		overlaps := false
		for _, p := range picked {
			if c.Start < p.End && c.End > p.Start {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		picked = append(picked, c)
		if len(picked) >= n {
			break
		}
	}
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].Start < picked[j].Start })
	return picked
}
