package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// srtMaxWords is the longest a single subtitle cue gets before it is cut at a
// word boundary, so a long sentence does not become one wall of text.
const srtMaxWords = 10

func srtTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int(sec*1000 + 0.5)
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// endsSentence reports whether a word closes a sentence in either script.
func endsSentence(w string) bool {
	w = strings.TrimRightFunc(w, func(r rune) bool { return unicode.IsSpace(r) || r == '"' || r == '»' || r == ')' })
	if w == "" {
		return false
	}
	switch []rune(w)[len([]rune(w))-1] {
	case '.', '!', '?', '؟', '؛', '…':
		return true
	}
	return false
}

// buildSRT turns scene start times and durations into SRT text.
func buildSRT(scenes []*Scene, starts, durs []float64) string {
	return buildSRTDir("", scenes, starts, durs)
}

// buildSRTDir is buildSRT with the project dir, so cues follow the word timings
// the free voice saved. Each cue covers one sentence (or up to srtMaxWords),
// timed from the narration instead of one cue per whole scene.
func buildSRTDir(pdir string, scenes []*Scene, starts, durs []float64) string {
	var sb strings.Builder
	n := 0
	for i, sc := range scenes {
		words := strings.Fields(sc.Text)
		if len(words) == 0 || i >= len(starts) || i >= len(durs) {
			continue
		}
		t0, t1 := speechSpan(sc, starts[i], durs[i])
		wd, ok := realWordDurations(pdir, sc, len(words))
		if !ok {
			wd = wordDurations(words, t1-t0)
		}
		// cut the sentence into cues: at punctuation, or every srtMaxWords
		type span struct{ from, to int }
		var cues []span
		from := 0
		for k := range words {
			if k == len(words)-1 || endsSentence(words[k]) || k-from+1 >= srtMaxWords {
				cues = append(cues, span{from, k + 1})
				from = k + 1
			}
		}
		t := t0
		for _, c := range cues {
			d := 0.0
			for k := c.from; k < c.to; k++ {
				d += wd[k]
			}
			text := strings.Join(words[c.from:c.to], " ")
			if strings.TrimSpace(text) == "" {
				continue
			}
			n++
			fmt.Fprintf(&sb, "%d\n%s --> %s\n%s\n\n", n, srtTime(t), srtTime(t+d), text)
			t += d
		}
	}
	return sb.String()
}

// writeSRT saves subtitles next to the rendered video and returns the file name.
func writeSRT(p *Project, starts, durs []float64) (string, error) {
	name := "output.srt"
	err := os.WriteFile(filepath.Join(p.dir, name), []byte(buildSRTDir(p.dir, p.Scenes, starts, durs)), 0o644)
	return name, err
}
