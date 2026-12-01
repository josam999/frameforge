package main

import (
	"strings"
	"testing"
)

func TestMediaKindOf(t *testing.T) {
	if k, _, err := mediaKindOf("Clip.MOV"); err != nil || k != "video" {
		t.Fatalf("mov: %v %v", k, err)
	}
	if k, _, err := mediaKindOf("a.png"); err != nil || k != "image" {
		t.Fatalf("png: %v %v", k, err)
	}
	if _, _, err := mediaKindOf("a.exe"); err == nil {
		t.Fatal("exe must be rejected")
	}
}

func TestAttachImageAndRejectBadInput(t *testing.T) {
	st, _ := newTestServer(t)
	p, _ := st.newProject("t", "a")
	p.Scenes = []*Scene{{Text: "a"}}
	if err := st.attachMedia(p, 0, "x.png", strings.NewReader("not really a png but allowed")); err != nil {
		t.Fatal(err)
	}
	if p.Scenes[0].MediaKind != "image" || p.Scenes[0].Media == "" {
		t.Fatalf("media not set: %+v", p.Scenes[0])
	}
	if err := st.attachMedia(p, 0, "x.txt", strings.NewReader("x")); err == nil {
		t.Fatal("txt must be rejected")
	}
	if err := st.attachMedia(p, 5, "x.png", strings.NewReader("x")); err == nil {
		t.Fatal("bad scene index must be rejected")
	}
	if err := st.attachMedia(p, 0, "x.mp4", strings.NewReader("garbage")); err == nil {
		t.Fatal("unreadable video must be rejected")
	}
}
