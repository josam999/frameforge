package main

import "testing"

func TestTemplatesNormalize(t *testing.T) {
	for _, tp := range builtinTemplates() {
		s := tp.Style.apply(defaultSettings())
		if !transitions[s.Transition] {
			t.Errorf("%s: unknown transition %q", tp.ID, s.Transition)
		}
		if tp.Style.Orientation == "" {
			t.Errorf("%s: no orientation", tp.ID)
		}
	}
}

func TestStyleAppliesPerProject(t *testing.T) {
	st, h := newTestServer(t)
	_ = h
	p, _ := st.newProject("t", "a")
	if st.effective(p).Orientation != "vertical" {
		t.Fatal("default must be vertical")
	}
	tpl, _ := templateByID("explainer")
	s := tpl.Style
	if err := st.setStyle(p, &s, tpl.Label); err != nil {
		t.Fatal(err)
	}
	if st.effective(p).Orientation != "horizontal" || st.Settings.Orientation != "vertical" {
		t.Fatal("style must change the project only, not the global settings")
	}
}

func TestOrientationChangeDropsFootage(t *testing.T) {
	st, _ := newTestServer(t)
	p, _ := st.newProject("t", "a")
	p.Scenes = []*Scene{{Text: "a", Media: "m.mp4", MediaKind: "video"}}
	tpl, _ := templateByID("explainer")
	s := tpl.Style
	st.setStyle(p, &s, "x")
	if p.Scenes[0].Media != "" {
		t.Fatal("footage must be re-fetched after an orientation change")
	}
}

func TestPresetRoundTrip(t *testing.T) {
	st, h := newTestServer(t)
	if r := call(h, "POST", "/api/presets", `{"name":"  my   look "}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if n := st.presetNames(); len(n) != 1 || n[0] != "my look" {
		t.Fatalf("names: %v", n)
	}
	p, _ := st.newProject("t", "a")
	if r := call(h, "POST", "/api/projects/"+p.ID+"/style", `{"preset":"my look"}`); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if r := call(h, "POST", "/api/projects/"+p.ID+"/style", `{"preset":"nope"}`); r.Code != 400 {
		t.Fatalf("unknown preset must be 400, got %d", r.Code)
	}
	if r := call(h, "DELETE", "/api/presets/my%20look", ""); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
}
