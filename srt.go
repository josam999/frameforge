package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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

// buildSRT turns scene start times and durations into SRT text. Each cue
// ends where the next scene begins, so cues never overlap during transitions.
func buildSRT(scenes []*Scene, starts, durs []float64) string {
	var sb strings.Builder
	for i, sc := range scenes {
		end := starts[i] + durs[i]
		if i+1 < len(scenes) {
			end = starts[i+1]
		}
		fmt.Fprintf(&sb, "%d\n%s --> %s\n%s\n\n", i+1,
			srtTime(starts[i]), srtTime(end), strings.TrimSpace(sc.Text))
	}
	return sb.String()
}

// writeSRT saves subtitles next to the rendered video and returns the file name.
func writeSRT(p *Project, starts, durs []float64) (string, error) {
	name := "output.srt"
	err := os.WriteFile(filepath.Join(p.dir, name), []byte(buildSRT(p.Scenes, starts, durs)), 0o644)
	return name, err
}
