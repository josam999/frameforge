package clips

import (
	"fmt"
	"strings"
)

// Caption animation modes. Pop is the short-video style: words land one at a time and
// the word being spoken is highlighted and bounces.
const (
	AnimNone = "none"
	AnimPop  = "pop"
)

// ASS override blocks used by ASSPop.
//
//	popIn      the word being spoken: gold, starts small, overshoots, settles
//	popReset   back to the style colour for the next word
//	popHidden  a word that has not been spoken yet: transparent, but still measured
//
// The hidden words are drawn rather than dropped so the line keeps its final width and
// nothing shifts sideways as the words arrive.
const (
	// popIn is the word being spoken: gold, a thicker outline and a quick vertical stretch
	// that settles. Nothing here changes the word's width on purpose: scaling a word
	// sideways (\\fscx) reflows the line, and measured frames showed the neighbouring word
	// sliding sideways on every pop. A vertical scale and a border pulse move nothing.
	popIn     = `{\c&H0000C8FF&\bord5\t(0,90,\bord10\fscy116)\t(90,200,\bord5\fscy100)}`
	popReset  = `{\r}`
	popHidden = `{\alpha&HFF&}`
)

// ASSPop builds a subtitle file whose captions move: every word gets its own event and
// pops when it is spoken.
//
// The override tags sit only between words, never inside one. libass shapes each run
// between tags on its own, so a tag inside an Arabic word breaks the joins: measured, a
// colour tag after "ال" turned "الاتنين" into "لا" plus a stray alef. Splitting at word
// boundaries keeps every word shaped as a whole and the bidi order untouched.
func ASSPop(words []Word, clipStart float64, chunkWords int) string {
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
		for k := i; k < end; k++ {
			start := mathMax(words[k].Start-clipStart, 0)
			stop := words[k].End - clipStart + 0.45
			if k+1 < len(words) {
				if next := words[k+1].Start - clipStart; next > start+0.08 {
					stop = mathMin(next, stop)
				}
			}
			if stop <= start {
				stop = start + 0.12
			}
			line := popLine(words[i:end], k-i)
			if hasArabic(line) {
				line = "\u202b" + line + "\u202c"
			}
			fmt.Fprintf(&b, "Dialogue: 0,%s,%s,AR,,0,0,0,,%s\n", assTime(start), assTime(stop), line)
		}
	}
	return b.String()
}

// popLine renders one chunk with word current as the spoken word: the words before it are
// plain, it pops in gold, and the words after it are hidden but still occupy their space.
func popLine(chunk []Word, current int) string {
	parts := make([]string, 0, len(chunk))
	for j, w := range chunk {
		switch {
		case j < current:
			parts = append(parts, w.Text)
		case j == current:
			parts = append(parts, popIn+w.Text+popReset)
		default:
			parts = append(parts, popHidden+w.Text+popReset)
		}
	}
	// libass lays the tagged runs of a line out left to right even inside an RTL embedding
	// (measured: with no tags "كل فيديو" reads right to left, with one colour tag the same
	// text came out "فيديو كل" and the highlight walked left to right). So for an Arabic
	// chunk the runs are written in reverse: the first spoken word lands on the right and
	// the highlight moves leftward. Each word is still shaped whole, so joins are intact.
	if hasArabic(strings.Join(texts(chunk), " ")) {
		for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
			parts[i], parts[j] = parts[j], parts[i]
		}
	}
	return strings.Join(parts, " ")
}

func texts(chunk []Word) []string {
	t := make([]string, len(chunk))
	for i, w := range chunk {
		t[i] = w.Text
	}
	return t
}

func mathMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
