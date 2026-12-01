package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

// Caption styles. "classic" is the old static drawtext caption; the rest are
// rendered through ASS subtitles (libass shapes Arabic properly).
const (
	capClassic = "classic"
	capKaraoke = "karaoke" // a few words on screen, the spoken word highlighted
	capWord    = "word"    // one word at a time with a small pop
	capBox     = "box"     // whole sentence on a dark box
)

var hexColorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// assColor converts #RRGGBB to the ASS &HAABBGGRR form.
func assColor(hex string, def string) string {
	if !hexColorRe.MatchString(hex) {
		hex = def
	}
	return fmt.Sprintf("&H00%s%s%s&", strings.ToUpper(hex[5:7]), strings.ToUpper(hex[3:5]), strings.ToUpper(hex[1:3]))
}

// wordWeights estimates how long each word takes to say: its length plus a
// pause after sentence punctuation.
func wordWeights(words []string) []float64 {
	w := make([]float64, len(words))
	for i, s := range words {
		n := 0
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				n++
			}
		}
		x := float64(n) + 1.5
		if strings.ContainsAny(s[len(s)-1:], ".!?,;:") || strings.HasSuffix(s, "،") || strings.HasSuffix(s, "؟") || strings.HasSuffix(s, "؛") {
			x += 3
		}
		w[i] = x
	}
	return w
}

// wordDurations splits total seconds across words by weight.
func wordDurations(words []string, total float64) []float64 {
	w := wordWeights(words)
	sum := 0.0
	for _, x := range w {
		sum += x
	}
	out := make([]float64, len(w))
	for i, x := range w {
		out[i] = total * x / sum
	}
	return out
}

// pages groups words into on-screen chunks of at most per words.
func pages(words []string, per int) [][]string {
	var out [][]string
	for i := 0; i < len(words); i += per {
		j := i + per
		if j > len(words) {
			j = len(words)
		}
		out = append(out, words[i:j])
	}
	return out
}

func assTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	cs := int(sec*100 + 0.5)
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

var assEscaper = strings.NewReplacer("\\", "\\\\", "{", "(", "}", ")", "\n", " ")

func assText(s string) string { return assEscaper.Replace(s) }

type capOpts struct {
	W, H      int
	Style     string
	Font      string
	Size      int
	Color     string
	Highlight string
}

// speechSpan is when a scene's narration is audible on the final timeline.
func speechSpan(sc *Scene, start, sceneLen float64) (float64, float64) {
	d := sc.Duration
	if d <= 0 || d > sceneLen {
		d = sceneLen
	}
	return start, start + d
}

// buildASS writes the whole video's captions as one ASS script.
func buildASS(scenes []*Scene, starts, durs []float64, o capOpts) string {
	size := o.Size
	if size <= 0 {
		size = int(float64(o.H) * 0.055)
	}
	marginV := int(float64(o.H) * 0.10)
	perPage := 6
	switch {
	case o.H > o.W:
		perPage = 3
	case o.H == o.W:
		perPage = 4
	}
	border, shadow, backColor, borderStyle := 3, 0, "&H00000000&", 1
	if o.Style == capBox {
		borderStyle, border, shadow, backColor = 3, 14, 0, "&H99000000&"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", o.W, o.H)
	sb.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	base := assColor(o.Color, "#FFFFFF")
	hl := assColor(o.Highlight, "#FFD400")
	// libass karaoke: text starts in SecondaryColour and turns PrimaryColour as it is spoken
	primary, secondary := base, base
	if o.Style == capKaraoke {
		primary, secondary = hl, base
	}
	fmt.Fprintf(&sb, "Style: Default,%s,%d,%s,%s,&H00000000&,%s,-1,0,0,0,100,100,0,0,%d,%d,%d,2,40,40,%d,1\n\n",
		o.Font, size, primary, secondary, backColor, borderStyle, border, shadow, marginV)
	sb.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for i, sc := range scenes {
		words := strings.Fields(sc.Text)
		if len(words) == 0 {
			continue
		}
		t0, t1 := speechSpan(sc, starts[i], durs[i])
		wd := wordDurations(words, t1-t0)
		switch o.Style {
		case capBox:
			fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(t0), assTime(t1+0.2), assText(strings.Join(words, " ")))
		case capWord:
			t := t0
			for k, w := range words {
				end := t + wd[k]
				fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,{\\an2\\fscx80\\fscy80\\t(0,90,\\fscx100\\fscy100)}%s\n",
					assTime(t), assTime(end), assText(w))
				t = end
			}
		default: // karaoke
			t := t0
			k := 0
			for _, pg := range pages(words, perPage) {
				start := t
				var line strings.Builder
				for _, w := range pg {
					cs := int(wd[k]*100 + 0.5)
					if cs < 1 {
						cs = 1
					}
					fmt.Fprintf(&line, "{\\k%d}%s ", cs, assText(w))
					t += wd[k]
					k++
				}
				fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(start), assTime(t), strings.TrimSpace(line.String()))
			}
		}
	}
	return sb.String()
}

// ffEscape escapes a value used inside a filter option within a filtergraph
// (two levels: option, then graph).
func ffEscape(v string) string {
	opt := strings.NewReplacer("\\", "\\\\", ":", "\\:", "'", "\\'").Replace(v)
	return strings.NewReplacer("\\", "\\\\", "'", "\\'", ";", "\\;", ",", "\\,", "[", "\\[", "]", "\\]").Replace(opt)
}

var assOnce sync.Once
var assOK bool

// assAvailable reports whether this ffmpeg build has the libass "ass" filter.
func assAvailable() bool {
	assOnce.Do(func() {
		out, err := exec.Command("ffmpeg", "-hide_banner", "-filters").Output()
		assOK = err == nil && strings.Contains(string(out), " ass ")
	})
	return assOK
}
