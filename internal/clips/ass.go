package clips

import (
	"fmt"
	"strings"
)

// ASSHeader is the subtitle header for a 1080x1920 vertical canvas. Captions sit at
// MarginV 420 so they clear the app UI at the bottom of TikTok and Reels.
const ASSHeader = `[Script Info]
ScriptType: v4.00+
PlayResX: 1080
PlayResY: 1920
WrapStyle: 2
ScaledBorderAndShadow: yes

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding
Style: AR,` + CaptionFontFamily + `,120,&H00FFFFFF,&H00FFFFFF,&H00101010,&H80000000,-1,0,0,0,100,100,0,0,1,5,2,2,60,60,420,1

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
`

// ASS builds a subtitle file for one clip. Times are shifted so the clip starts at zero.
// Each chunk is a single static Dialogue event: no karaoke sweep, which keeps Arabic
// shaping and bidi order correct.
func ASS(words []Word, clipStart float64, chunkWords int) string {
	if chunkWords < 1 {
		chunkWords = 1
	}
	var b strings.Builder
	b.WriteString(ASSHeader)
	for i := 0; i < len(words); i += chunkWords {
		end := i + chunkWords
		if end > len(words) {
			end = len(words)
		}
		chunk := words[i:end]
		start := mathMax(chunk[0].Start-clipStart, 0)
		stop := mathMax(chunk[len(chunk)-1].End-clipStart, start+0.05)
		var parts []string
		for _, w := range chunk {
			parts = append(parts, w.Text)
		}
		line := strings.Join(parts, " ")
		if hasArabic(line) {
			// A line that starts with a Latin word (a product name) would otherwise be
			// laid out left to right, which reverses the order of the Arabic words.
			line = "\u202b" + line + "\u202c"
		}
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,AR,,0,0,0,,%s\n", assTime(start), assTime(stop), line)
	}
	return b.String()
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func assTime(t float64) string {
	if t < 0 {
		t = 0
	}
	h := int(t / 3600)
	m := int(t/60) % 60
	s := t - float64(h*3600+m*60)
	return fmt.Sprintf("%d:%02d:%05.2f", h, m, s)
}

// hasArabic reports whether s contains an Arabic letter.
func hasArabic(s string) bool {
	for _, r := range s {
		if r >= 0x0600 && r <= 0x06FF {
			return true
		}
	}
	return false
}
