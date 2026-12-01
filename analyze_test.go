package main

import (
	"strings"
	"testing"
)

func TestAnalyzeWeakOpening(t *testing.T) {
	script := "Hello everyone and welcome to my channel where today we are going to talk about something interesting for a long while, honestly. Water is vital. Most people drink too little of it every single day and never notice the effects on their focus. Why does it matter? Because your brain is mostly water and even mild dehydration slows you down quite a lot, and it also changes your mood during the afternoon hours."
	a := analyzeLocal(script)
	if a.Score > 40 {
		t.Fatalf("weak opening must score low, got %d", a.Score)
	}
	if wordCount(a.Hook) > hookMaxWords {
		t.Fatalf("hook too long: %q", a.Hook)
	}
	if a.Scenes[0] != a.Hook {
		t.Fatal("hook must be the first scene")
	}
	for _, s := range a.Scenes[1:] {
		if wordCount(s) > sceneMaxWords+4 {
			t.Fatalf("scene too long (%d words): %q", wordCount(s), s)
		}
	}
	if len(a.Notes) == 0 {
		t.Fatal("expected advice")
	}
}

func TestAnalyzeStrongOpening(t *testing.T) {
	a := analyzeLocal("Why do we sleep? Sleep cleans your brain every night. Scientists found it in 2013.")
	if a.Score < 80 {
		t.Fatalf("strong opening scored %d", a.Score)
	}
	b := analyzeLocal("")
	if b.Score != 0 {
		t.Fatal("empty script")
	}
	c := analyzeLocal("ليه بننام؟ النوم بينضف المخ كل ليلة والعلماء اكتشفوا ده من سنين.")
	if c.Score < 80 || len(c.Scenes) == 0 {
		t.Fatalf("%+v", c)
	}
}

func TestAnalyzeApply(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "old")
	p.Scenes = []*Scene{{Text: "keep me please now", Media: "m.png", MediaKind: "image"}}
	r := call(h, "POST", "/api/projects/"+p.ID+"/analyze/apply", `{"scenes":["keep me please now","  new scene here  ",""]}`)
	if r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if len(p.Scenes) != 2 || p.Scenes[0].Media != "m.png" || p.Scenes[1].Text != "new scene here" {
		t.Fatalf("%+v", p.Scenes)
	}
	if !strings.Contains(p.Script, "new scene here") {
		t.Fatal("script not updated")
	}
	if r := call(h, "POST", "/api/projects/"+p.ID+"/analyze/apply", `{"scenes":[]}`); r.Code != 400 {
		t.Fatal("empty apply must fail")
	}
	if r := call(h, "POST", "/api/script/analyze", `{"script":"Why sleep? Because it matters a lot to you."}`); r.Code != 200 {
		t.Fatal(r.Code)
	}
}
