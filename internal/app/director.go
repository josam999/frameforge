package app

import (
	"fmt"
	"regexp"
	"strings"
)

// The smart director: Gemini plans each scene's editorial role, pacing,
// transition and caption behaviour, and a rule layer keeps the plan sane.
// Everything here is advisory: a bad or missing value falls back to the
// previous behaviour, never to a failed render.

var directorRoles = map[string]bool{
	"hook": true, "context": true, "problem": true, "claim": true,
	"explanation": true, "evidence": true, "example": true, "contrast": true,
	"reveal": true, "consequence": true, "transition": true, "cta": true,
	"conclusion": true,
}

var directorPacing = map[string]bool{"calm": true, "steady": true, "fast": true, "punchy": true}

// Caption modes the caption engine understands per scene.
var directorCapModes = map[string]bool{
	"punch": true, "pop": true, "clean": true, "minimal": true, "off": true,
}

// shotLenFor maps pacing to the target length of one stock shot in seconds.
// "" keeps the previous fixed value, so old projects render identically.
func shotLenFor(pacing string) float64 {
	switch pacing {
	case "punchy":
		return 1.8
	case "fast":
		return 2.5
	case "steady":
		return 3.5
	case "calm":
		return 5.0
	}
	return 2.5
}

// transitionFor is the default scene-boundary transition per pacing when the
// AI picked none or an invalid one.
func transitionFor(pacing string) string {
	switch pacing {
	case "calm":
		return "fade"
	case "steady":
		// Not "dissolve": ffmpeg's xfade dissolve is a random-noise dissolve, which
		// looks like film grain over the cut instead of a clean transition.
		return "fade"
	case "fast", "punchy":
		return "slideleft"
	}
	return "fade"
}

// capModeFor picks a caption behaviour when the AI did not.
func capModeFor(role, pacing string) string {
	if pacing == "calm" {
		return "minimal"
	}
	switch role {
	case "hook", "reveal", "contrast", "cta":
		return "punch"
	}
	if pacing == "punchy" {
		return "punch"
	}
	return "pop"
}

// guessRole classifies a scene from its text when the AI sent no valid role.
// Keyword lists cover Egyptian/Modern Standard Arabic and English.
func guessRole(text string, i, total int) string {
	t := strings.ToLower(text)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(t, w) {
				return true
			}
		}
		return false
	}
	switch {
	case i == 0:
		return "hook"
	case i == total-1:
		return "conclusion"
	case has("لكن", "ولكن", "however", "but ", "بينما", "instead", "على العكس"):
		return "contrast"
	case has("مشكلة", "المشكله", "problem", "issue", "خطأ", "خطر"):
		return "problem"
	case has("مثلا", "مثال", "for example", "example"):
		return "example"
	case has("لأن", "لان", "because", "يعني", "therefore", "لذلك"):
		return "explanation"
	case has("النتيجة", "result", "finally", "في النهاية", "وبالتالي"):
		return "consequence"
	}
	if i == 1 {
		return "claim"
	}
	return "explanation"
}

// applyDirectorRules fills and normalizes the editorial fields of every
// scene: invalid or missing values are replaced by keyword/pacing defaults.
func applyDirectorRules(scenes []*Scene) {
	n := len(scenes)
	for i, sc := range scenes {
		role := strings.ToLower(strings.TrimSpace(sc.Role))
		if !directorRoles[role] {
			role = guessRole(sc.Text, i, n)
		}
		sc.Role = role

		if sc.Energy < 0 {
			sc.Energy = 0
		}
		if sc.Energy > 1 {
			sc.Energy = 1
		}
		if sc.Energy == 0 {
			sc.Energy = 0.55
		}

		pacing := strings.ToLower(strings.TrimSpace(sc.Pacing))
		if !directorPacing[pacing] {
			switch {
			case sc.Energy >= 0.78:
				pacing = "punchy"
			case sc.Energy >= 0.58:
				pacing = "fast"
			default:
				pacing = "steady"
			}
		}
		sc.Pacing = pacing

		mode := strings.ToLower(strings.TrimSpace(sc.CaptionMode))
		if !directorCapModes[mode] {
			mode = capModeFor(role, pacing)
		}
		sc.CaptionMode = mode

		if !transitions[sc.Transition] {
			sc.Transition = transitionFor(pacing)
		}

		// Emphasis phrases must be copied from the scene text, at most 3.
		keep := sc.Emphasis[:0]
		for _, e := range sc.Emphasis {
			e = strings.TrimSpace(e)
			if e != "" && strings.Contains(sc.Text, e) {
				keep = append(keep, e)
			}
			if len(keep) == 3 {
				break
			}
		}
		sc.Emphasis = keep
	}
}

// wordTokenRe matches word characters in any language (Arabic included) so
// the integrity check compares real words, not punctuation or spacing.
var wordTokenRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

func scriptTokens(text string) []string {
	return wordTokenRe.FindAllString(strings.ToLower(text), -1)
}

// validateScriptIntegrity guarantees the scene planner did not silently lose,
// duplicate or reorder a single word of the user's script. The check compares
// the lowercased word sequence of the script against the joined scene texts.
func validateScriptIntegrity(script string, scenes []*Scene) error {
	expected := scriptTokens(script)
	var parts []string
	for _, sc := range scenes {
		parts = append(parts, sc.Text)
	}
	actual := scriptTokens(strings.Join(parts, " "))
	if len(expected) != len(actual) {
		return fmt.Errorf("scene plan has %d words, the script has %d", len(actual), len(expected))
	}
	for i := range expected {
		if expected[i] != actual[i] {
			return fmt.Errorf("scene plan changed the script near word %d", i+1)
		}
	}
	return nil
}

// keyPool accepts one key or several fallback keys separated by commas,
// semicolons or new lines, in the order they should be tried.
func keyPool(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, piece := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		k := strings.TrimSpace(piece)
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// directorPrompt asks Gemini for the full editorial plan per scene. It keeps
// the hard rule the integrity check relies on: the exact original text,
// unchanged, in the same order.
func directorPrompt(script string) string {
	return `You are the editorial director of a short video. Split this script into scenes.
HARD RULE: the scenes together must contain every word of the script, unchanged, in the original order and language. Do not rewrite, translate, summarize or drop anything.

For each scene return:
- "text": the exact narration sentence(s), unchanged
- "keywords": 2-4 English search keywords for stock footage that visually fits the scene
- "role": hook, context, problem, claim, explanation, evidence, example, contrast, reveal, consequence, transition, cta or conclusion
- "pacing": calm, steady, fast or punchy (how quickly shots should change)
- "energy": 0.0-1.0 editorial energy
- "caption_mode": punch (1-2 words, hard pop), pop (a few words, active word highlighted), clean (fuller phrases, calm), minimal (whole sentence, quiet) or off (no captions for this scene)
- "transition": fade, dissolve, slideleft, slideright, wipeleft, circleopen, radial or smoothleft for the boundary AFTER this scene
- "emphasis": 0-3 short exact phrases copied from the scene that deserve a colour highlight

Directorial rules: hooks and reveals are punchy; explanations are steady; a contrast or result can slow down. Do not make every scene punchy.
Return JSON only: {"scenes":[{"text":"...","keywords":"...","role":"...","pacing":"...","energy":0.7,"caption_mode":"...","transition":"...","emphasis":["..."]}]}
Aim for 4-10 scenes. Script:

` + script
}
