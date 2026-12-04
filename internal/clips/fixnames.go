package clips

import "strings"

// FixPair is one correction: the words the model heard, and what should be shown.
type FixPair struct {
	Heard string // one or more space-separated words, matched case-insensitively
	Shown string
}

// ParseFixes reads corrections in the form "heard=shown,heard=shown". An empty
// string means no corrections. Pairs are applied in the order given.
func ParseFixes(spec string) []FixPair {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil
	}
	var out []FixPair
	for _, chunk := range strings.Split(spec, ",") {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		parts := strings.SplitN(chunk, "=", 2)
		if len(parts) != 2 {
			continue
		}
		heard := strings.TrimSpace(parts[0])
		shown := strings.TrimSpace(parts[1])
		if heard == "" || shown == "" {
			continue
		}
		out = append(out, FixPair{Heard: heard, Shown: shown})
	}
	return out
}

// FixNames replaces sequences of transcribed words with the spelling the speaker
// actually used. Product names are the common case: a model that has never seen
// "FrameForge" writes something that sounds close, and that wrong word is what
// ends up burned into the caption.
func FixNames(words []Word, fixes []FixPair) []Word {
	if len(fixes) == 0 || len(words) == 0 {
		return words
	}
	for _, f := range fixes {
		heard := strings.Fields(f.Heard)
		if len(heard) == 0 {
			continue
		}
		var out []Word
		for i := 0; i < len(words); i++ {
			if i+len(heard) <= len(words) && matchRun(words[i:], heard) {
				last := words[i+len(heard)-1]
				kept := words[i]
				kept.Text = f.Shown
				if last.End > kept.End {
					kept.End = last.End
				}
				out = append(out, kept)
				i += len(heard) - 1
				continue
			}
			out = append(out, words[i])
		}
		words = out
	}
	return words
}

func matchRun(words []Word, heard []string) bool {
	for i, h := range heard {
		if !strings.EqualFold(trimWord(words[i].Text), h) {
			return false
		}
	}
	return true
}

func trimWord(s string) string {
	return strings.Trim(s, " \t\n.,،؛:!?؟\"'«»()[]{}")
}
