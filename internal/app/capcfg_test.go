package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAssColorAlpha(t *testing.T) {
	if got := assColorA("#112233", "#000000", 128); got != "&H80332211&" {
		t.Fatalf("got %s", got)
	}
}

func TestBuildASSNewOptions(t *testing.T) {
	sc := []*Scene{{Text: "hello brave world", Duration: 3}}
	o := capOpts{W: 720, H: 1280, Style: capWord, Font: "F", Color: "#FFFFFF", Highlight: "#FFD400",
		Configured: true, OutlineColor: "#FF0000", OutlineWidth: 6, BoxColor: "#00FF00", BoxOpacity: 50,
		Position: "top", Animation: "slide", Uppercase: true, Bold: false}
	out := buildASS(sc, []float64{0}, []float64{3}, o)
	for _, want := range []string{"&H000000FF&", ",0,0,0,0,100,100,0,0,1,6,0,8,", "\\an8", "\\move(", "HELLO"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	o.Style, o.Position, o.Animation = capBox, "middle", "fade"
	out = buildASS(sc, []float64{0}, []float64{3}, o)
	// 50% opacity -> alpha 0x80 (255-127), box colour green, border style 3, centered
	for _, want := range []string{"&H8000FF00&", ",3,14,0,5,", "\\an5", "\\fad("} {
		if !strings.Contains(out, want) {
			t.Fatalf("box: missing %q in:\n%s", want, out)
		}
	}
	// unconfigured options keep the old look
	old := buildASS(sc, []float64{0}, []float64{3}, capOpts{W: 720, H: 1280, Style: capWord, Font: "F"})
	if !strings.Contains(old, ",-1,0,0,0,100,100,0,0,1,3,0,2,") || !strings.Contains(old, "\\fscx80") {
		t.Fatalf("old defaults changed:\n%s", old)
	}
}

func TestCaptionSettingsNormalize(t *testing.T) {
	s := defaultSettings()
	s.CaptionOutlineColor, s.CaptionOutlineWidth, s.CaptionBoxOpacity = "red", 99, 500
	s.CaptionPosition, s.CaptionAnimation = "left", "spin"
	s.normalize()
	if s.CaptionOutlineColor != "#000000" || s.CaptionOutlineWidth != 3 || s.CaptionBoxOpacity != 60 ||
		s.CaptionPosition != "bottom" || s.CaptionAnimation != "auto" {
		t.Fatalf("not normalized: %+v", s)
	}
}

func TestProjectCaptionOverride(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "a")
	if st.effective(p).CaptionColor != "#FFFFFF" {
		t.Fatal("default colour")
	}
	body := `{"style":"box","font":"X","size":60,"color":"#112233","highlight":"#445566","outline_color":"#778899","outline_width":5,"box_color":"#AABBCC","box_opacity":80,"position":"top","animation":"pop","uppercase":true,"bold":false}`
	r := call(h, "PUT", "/api/projects/"+p.ID+"/captions", body)
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	e := st.effective(p)
	if e.CaptionStyle != capBox || e.CaptionColor != "#112233" || e.CaptionPosition != "top" || !e.CaptionUppercase || e.CaptionBold || e.CaptionFontSize != 60 {
		t.Fatalf("override not applied: %+v", e)
	}
	if st.Settings.CaptionColor != "#FFFFFF" {
		t.Fatal("global settings must not change")
	}
	r = call(h, "GET", "/api/projects/"+p.ID+"/captions", "")
	var got struct {
		Override  *CaptionCfg `json:"override"`
		Effective CaptionCfg  `json:"effective"`
	}
	if json.Unmarshal(r.Body.Bytes(), &got) != nil || got.Override == nil || got.Effective.Color != "#112233" {
		t.Fatalf("get: %s", r.Body.String())
	}
	// survives a style change (template) and a reload
	tpl, _ := templateByID("reels")
	s := tpl.Style
	st.setStyle(p, &s, tpl.Label)
	if st.effective(p).CaptionColor != "#112233" {
		t.Fatal("override must stay on top of a template")
	}
	if r := call(h, "DELETE", "/api/projects/"+p.ID+"/captions", ""); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	if st.effective(p).CaptionColor != "#FFFFFF" || p.Captions != nil {
		t.Fatal("override not cleared")
	}
	if r := call(h, "PUT", "/api/projects/nope/captions", body); r.Code != 404 {
		t.Fatalf("missing project: %d", r.Code)
	}
}

func TestCaptionPreviewFrame(t *testing.T) {
	if !assAvailable() {
		t.Skip("no libass")
	}
	_, h := newTestServer(t)
	r := call(h, "POST", "/api/captions/preview", `{"captions":{"style":"karaoke","color":"#FFFFFF","highlight":"#FFD400","outline_color":"#000000","outline_width":3,"box_color":"#000000","box_opacity":60,"position":"middle","animation":"none","bold":true},"orientation":"vertical"}`)
	if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(r.Body.String(), "\x89PNG") {
		t.Fatalf("%d %q", r.Code, r.Body.String()[:min(80, r.Body.Len())])
	}
}
