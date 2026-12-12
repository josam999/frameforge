package app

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

// captionSizeRatio is the caption font size as a share of the frame height when
// the size setting is 0. The styled (ASS) captions and the plain drawtext
// fallback must agree, or the same settings give different sizes.
const captionSizeRatio = 0.055

// assColor converts #RRGGBB to the ASS &HAABBGGRR form.
func assColor(hex string, def string) string { return assColorA(hex, def, 0) }

// assColorA is assColor with an ASS alpha (0 = opaque, 255 = invisible).
func assColorA(hex string, def string, alpha int) string {
	if !hexColorRe.MatchString(hex) {
		hex = def
	}
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 255 {
		alpha = 255
	}
	return fmt.Sprintf("&H%02X%s%s%s&", alpha, strings.ToUpper(hex[5:7]), strings.ToUpper(hex[3:5]), strings.ToUpper(hex[1:3]))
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

	// Set by capOptsOf. Without Configured the old defaults apply.
	Configured   bool
	OutlineColor string
	OutlineWidth int
	BoxColor     string
	BoxOpacity   int // 0-100
	Position     string
	Animation    string
	Uppercase    bool
	Bold         bool
}

// anim resolves "auto" (word style pops, the rest stay still).
func (o capOpts) anim() string {
	switch o.Animation {
	case "none", "pop", "fade", "slide":
		return o.Animation
	}
	if o.Style == capWord {
		return "pop"
	}
	return "none"
}

// placement gives the ASS alignment and the anchor point of the caption block.
func (o capOpts) placement() (an int, x, y int) {
	marginV := int(float64(o.H) * 0.10)
	x = o.W / 2
	switch o.Position {
	case "top":
		return 8, x, marginV
	case "middle":
		return 5, x, o.H / 2
	}
	return 2, x, o.H - marginV
}

// animTag is the override block that animates one caption event in.
func (o capOpts) animTag() string {
	an, x, y := o.placement()
	switch o.anim() {
	case "pop":
		return fmt.Sprintf("{\\an%d\\fscx80\\fscy80\\t(0,90,\\fscx100\\fscy100)}", an)
	case "fade":
		return fmt.Sprintf("{\\an%d\\fad(150,100)}", an)
	case "slide":
		return fmt.Sprintf("{\\an%d\\move(%d,%d,%d,%d,0,160)\\fad(120,0)}", an, x, y+int(float64(o.H)*0.03), x, y)
	}
	return fmt.Sprintf("{\\an%d}", an)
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
	return buildASSDir("", scenes, starts, durs, o)
}

// buildASSDir is buildASS with the project dir, so scenes narrated by the
// free voice can use their measured word timings.
func buildASSDir(pdir string, scenes []*Scene, starts, durs []float64, o capOpts) string {
	size := o.Size
	if size <= 0 {
		size = int(float64(o.H) * captionSizeRatio)
	}
	marginV := int(float64(o.H) * 0.10)
	if !o.Configured {
		o.OutlineColor, o.OutlineWidth, o.BoxColor, o.BoxOpacity, o.Bold = "#000000", 3, "#000000", 60, true
	}
	an, _, _ := o.placement()
	perPage := 6
	switch {
	case o.H > o.W:
		perPage = 3
	case o.H == o.W:
		perPage = 4
	}
	border, shadow, borderStyle := o.OutlineWidth, 0, 1
	outline := assColor(o.OutlineColor, "#000000")
	backColor := "&H00000000&"
	if o.Style == capBox {
		// libass paints the opaque box with OutlineColour; the border width is the padding
		alpha := 255 - o.BoxOpacity*255/100
		borderStyle, border = 3, 14
		outline = assColorA(o.BoxColor, "#000000", alpha)
		backColor = outline
	}
	bold := 0
	if o.Bold {
		bold = -1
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
	fmt.Fprintf(&sb, "Style: Default,%s,%d,%s,%s,%s,%s,%d,0,0,0,100,100,0,0,%d,%d,%d,%d,40,40,%d,1\n\n",
		o.Font, size, primary, secondary, outline, backColor, bold, borderStyle, border, shadow, an, marginV)
	tag := o.animTag()
	fix := func(w string) string {
		if o.Uppercase {
			w = strings.ToUpper(w)
		}
		return assText(w)
	}
	sb.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for i, sc := range scenes {
		words := strings.Fields(sc.Text)
		if len(words) == 0 {
			continue
		}
		// Displayed words drop surrounding punctuation (dots, Arabic
		// ، ؛ ؟ ...). Timing keeps the original words untouched; a word
		// that is only punctuation keeps its text so it never blanks.
		dw := make([]string, len(words))
		for k, w := range words {
			dw[k] = strings.TrimFunc(w, unicode.IsPunct)
			if dw[k] == "" {
				dw[k] = w
			}
		}
		t0, t1 := speechSpan(sc, starts[i], durs[i])
		wd, ok := realWordDurations(pdir, sc, len(words))
		if !ok {
			wd = wordDurations(words, t1-t0)
		}

		// Smart director: a scene can override how its captions behave.
		// punch = very short chunks, forced pop; pop = short chunks, forced
		// pop; clean = fuller phrases without the word sweep; minimal = the
		// whole sentence, quiet fade; off = no captions for this scene.
		mode := sc.CaptionMode
		if !directorCapModes[mode] {
			mode = ""
		}
		if mode == "off" {
			continue
		}
		scPer, scTag, sweep := perPage, tag, true
		switch mode {
		case "punch":
			scPer = 2
			scTag = fmt.Sprintf("{\\an%d\\fscx80\\fscy80\\t(0,90,\\fscx100\\fscy100)}", an)
		case "pop":
			if scPer > 3 {
				scPer = 3
			}
			scTag = fmt.Sprintf("{\\an%d\\fscx80\\fscy80\\t(0,90,\\fscx100\\fscy100)}", an)
		case "clean":
			scPer, sweep = 8, false
		case "minimal":
			scPer, sweep = 1<<30, false
			scTag = fmt.Sprintf("{\\an%d\\fad(220,160)}", an)
		}
		// Emphasis phrases from the director get the highlight colour.
		normWord := func(s string) string { return strings.ToLower(strings.TrimFunc(s, unicode.IsPunct)) }
		emph := map[string]bool{}
		for _, e := range sc.Emphasis {
			for _, w := range strings.Fields(e) {
				if n := normWord(w); n != "" {
					emph[n] = true
				}
			}
		}
		mark := func(w string) string {
			if emph[normWord(w)] {
				return "{\\1c" + hl + "}" + fix(w) + "{\\1c" + base + "}"
			}
			return fix(w)
		}
		switch o.Style {
		case capBox:
			mw := make([]string, len(dw))
			for k := range dw {
				mw[k] = mark(dw[k])
			}
			fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s%s\n", assTime(t0), assTime(t1+0.2), scTag, strings.Join(mw, " "))
		case capWord:
			t := t0
			for k := range words {
				end := t + wd[k]
				fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s%s\n",
					assTime(t), assTime(end), scTag, mark(dw[k]))
				t = end
			}
		default: // karaoke
			if !sweep {
				// clean / minimal: phrase-level cards timed to the real word
				// spans. No \k sweep, so they are safe for Arabic too.
				t := t0
				k := 0
				for _, pg := range pages(words, scPer) {
					start := t
					var line []string
					for range pg {
						line = append(line, mark(dw[k]))
						t += wd[k]
						k++
					}
					fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s%s\n",
						assTime(start), assTime(t), scTag, strings.Join(line, " "))
				}
				continue
			}
			if arabicRe.MatchString(sc.Text) {
				// libass always sweeps \k karaoke left-to-right in pixel
				// space, which is backwards for Arabic, and bidi reorders
				// karaoke lines inconsistently (verified with this ffmpeg
				// build). One exactly-timed word on screen at a time is
				// always correct. The style's primary colour is the highlight
				// (that is what a karaoke sweep paints), so each event has to
				// ask for the normal caption colour explicitly, or every word
				// would look like the spoken one.
				t := t0
				base := "{\\1c" + assColor(o.Color, "#FFFFFF") + "}"
				for k := range words {
					end := t + wd[k]
					fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s%s%s\n",
						assTime(t), assTime(end), scTag, base, mark(dw[k]))
					t = end
				}
				continue
			}
			t := t0
			k := 0
			for _, pg := range pages(words, scPer) {
				start := t
				var line strings.Builder
				for range pg {
					cs := int(wd[k]*100 + 0.5)
					if cs < 1 {
						cs = 1
					}
					fmt.Fprintf(&line, "{\\k%d}%s ", cs, mark(dw[k]))
					t += wd[k]
					k++
				}
				fmt.Fprintf(&sb, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n", assTime(start), assTime(t), scTag+strings.TrimSpace(line.String()))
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
