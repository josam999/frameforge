package app

import (
	"strings"
	"testing"
)

func TestKeyPool(t *testing.T) {
	got := keyPool("k1, k2\nk3;k1,,  \nk2")
	if len(got) != 3 || got[0] != "k1" || got[1] != "k2" || got[2] != "k3" {
		t.Fatalf("keyPool dedupe/order: %v", got)
	}
	if keyPool("") != nil || keyPool(" , ; \n") != nil {
		t.Fatal("empty input must give an empty pool")
	}
}

func TestValidateScriptIntegrityPass(t *testing.T) {
	script := "القاهرة مدينة كبيرة. النيل بيعدي منها!"
	scenes := []*Scene{{Text: "القاهرة مدينة كبيرة."}, {Text: "النيل بيعدي منها!"}}
	if err := validateScriptIntegrity(script, scenes); err != nil {
		t.Fatalf("identical words must pass: %v", err)
	}
}

func TestValidateScriptIntegrityDetectsLoss(t *testing.T) {
	script := "one two three four"
	scenes := []*Scene{{Text: "one two four"}}
	if err := validateScriptIntegrity(script, scenes); err == nil {
		t.Fatal("a dropped word must fail")
	}
}

func TestValidateScriptIntegrityDetectsReorder(t *testing.T) {
	script := "القطار وصل متأخر جدا"
	scenes := []*Scene{{Text: "القطار جدا وصل متأخر"}}
	if err := validateScriptIntegrity(script, scenes); err == nil {
		t.Fatal("reordered Arabic words must fail")
	}
	if err := validateScriptIntegrity(script, scenes); err != nil && strings.Contains(err.Error(), "القطار") {
		t.Fatal("the error must not quote the script")
	}
}

func TestValidateScriptIntegrityDetectsRewrite(t *testing.T) {
	script := "the economy grew fast"
	scenes := []*Scene{{Text: "the economy grew quickly"}}
	if err := validateScriptIntegrity(script, scenes); err == nil {
		t.Fatal("a rewritten word must fail")
	}
}

func TestApplyDirectorRulesDefaults(t *testing.T) {
	scenes := []*Scene{
		{Text: "تخيل إنك تقدر تعمل فيديو في دقيقة"},
		{Text: "المشكلة إن المونتاج بياخد وقت طويل"},
		{Text: "لكن في طريقة أسرع دلوقتي"},
		{Text: "وفي النهاية هتوفر ساعات كل أسبوع"},
	}
	applyDirectorRules(scenes)
	if scenes[0].Role != "hook" || scenes[len(scenes)-1].Role != "conclusion" {
		t.Fatalf("first/last roles: %s / %s", scenes[0].Role, scenes[len(scenes)-1].Role)
	}
	if scenes[1].Role != "problem" || scenes[2].Role != "contrast" {
		t.Fatalf("keyword roles: %s / %s", scenes[1].Role, scenes[2].Role)
	}
	for i, sc := range scenes {
		if !directorPacing[sc.Pacing] || !directorCapModes[sc.CaptionMode] || !transitions[sc.Transition] {
			t.Fatalf("scene %d got invalid values: %+v", i, sc)
		}
		if sc.Energy <= 0 || sc.Energy > 1 {
			t.Fatalf("scene %d energy out of range: %v", i, sc.Energy)
		}
	}
}

func TestApplyDirectorRulesKeepsValidAndFixesInvalid(t *testing.T) {
	scenes := []*Scene{
		{Text: "a calm opening line", Role: "context", Pacing: "calm", CaptionMode: "minimal", Transition: "fade", Energy: 0.2},
		{Text: "junk values everywhere", Role: "WRONG", Pacing: "WRONG", CaptionMode: "WRONG", Transition: "WRONG", Energy: 9},
	}
	applyDirectorRules(scenes)
	if scenes[0].Role != "context" || scenes[0].Pacing != "calm" || scenes[0].CaptionMode != "minimal" || scenes[0].Transition != "fade" {
		t.Fatalf("valid values must survive: %+v", scenes[0])
	}
	s := scenes[1]
	if s.Role == "WRONG" || s.Pacing == "WRONG" || s.CaptionMode == "WRONG" || s.Transition == "WRONG" {
		t.Fatalf("invalid values must be replaced: %+v", s)
	}
	if s.Energy != 1 {
		t.Fatalf("energy must clamp to 1, got %v", s.Energy)
	}
}

func TestApplyDirectorRulesEmphasis(t *testing.T) {
	sc := &Scene{Text: "النتيجة كانت مفاجأة كبيرة للجميع", Emphasis: []string{"مفاجأة", "كلمة مش موجودة", "  ", "كبيرة", "للجميع", "extra"}}
	applyDirectorRules([]*Scene{sc})
	if len(sc.Emphasis) > 3 {
		t.Fatalf("at most 3 emphasis phrases, got %v", sc.Emphasis)
	}
	for _, e := range sc.Emphasis {
		if !strings.Contains(sc.Text, e) {
			t.Fatalf("emphasis %q is not copied from the scene text", e)
		}
	}
	found := false
	for _, e := range sc.Emphasis {
		if e == "مفاجأة" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a real phrase must be kept: %v", sc.Emphasis)
	}
}

func TestShotLenAndTransitionDefaults(t *testing.T) {
	if shotLenFor("punchy") >= shotLenFor("calm") {
		t.Fatal("punchy shots must be shorter than calm shots")
	}
	if shotLenFor("") != 2.5 {
		t.Fatal("unknown pacing keeps the old 2.5s default")
	}
	if !transitions[transitionFor("calm")] || !transitions[transitionFor("fast")] || !transitions[transitionFor("")] {
		t.Fatal("default transitions must be real ffmpeg transitions")
	}
}

func TestCaptionModesPerScene(t *testing.T) {
	scenes := []*Scene{
		{Text: "first scene has no captions at all", CaptionMode: "off"},
		{Text: "a quiet sentence that fades in gently", CaptionMode: "minimal"},
		{Text: "short punchy words here", CaptionMode: "punch"},
		{Text: "the big reveal matters most", CaptionMode: "pop", Emphasis: []string{"reveal"}},
	}
	o := capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "Tajawal", Color: "#FFFFFF", Highlight: "#FFD400"}
	out := buildASSDir(t.TempDir(), scenes, []float64{0, 5, 10, 15}, []float64{5, 5, 5, 5}, o)
	if strings.Contains(out, "first scene") || strings.Contains(out, "captions at all") {
		t.Fatal("mode off must produce no captions for its scene")
	}
	if !strings.Contains(out, "\\fad(220,160)") {
		t.Fatal("minimal mode must use a quiet fade")
	}
	if !strings.Contains(out, "\\fscx80\\fscy80\\t(0,90,\\fscx100\\fscy100)") {
		t.Fatal("punch/pop modes must force the pop tag")
	}
	if !strings.Contains(out, "{\\1c&H") || !strings.Contains(out, "reveal") {
		t.Fatal("emphasis words must be wrapped in the highlight colour")
	}
}

func TestCleanModeHasNoKaraokeSweep(t *testing.T) {
	scenes := []*Scene{{Text: "a calm explanation with several words on screen", CaptionMode: "clean"}}
	o := capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "F"}
	out := buildASSDir(t.TempDir(), scenes, []float64{0}, []float64{4}, o)
	if strings.Contains(out, "{\\k") {
		t.Fatal("clean mode must not use the \\k sweep")
	}
	if !strings.Contains(out, "calm explanation") {
		t.Fatal("clean mode must still show the phrase")
	}
}

func TestArabicSceneKeepsOneWordPerEvent(t *testing.T) {
	scenes := []*Scene{{Text: "القاهرة مدينة جميلة جدا", CaptionMode: "punch"}}
	o := capOpts{W: 720, H: 1280, Style: capKaraoke, Font: "Tajawal"}
	out := buildASSDir(t.TempDir(), scenes, []float64{0}, []float64{4}, o)
	if strings.Contains(out, "{\\k") {
		t.Fatal("Arabic scenes never get a \\k sweep, whatever the mode")
	}
	n := strings.Count(out, "Dialogue:")
	if n != 4 {
		t.Fatalf("Arabic must be one timed word per event, got %d events for 4 words", n)
	}
}
