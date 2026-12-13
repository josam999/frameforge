package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A killed run strands a file for every stage it was in the middle of. Every one
// of them has to go: they can be hundreds of megabytes each on a phone.
func TestSweepTempsRemovesEveryKind(t *testing.T) {
	st := idleStore(t)
	dir := filepath.Join(st.dir, "projects", "p1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	temp := []string{
		"out.tmp.mp4",        // the mixed video, mid-encode
		"scene_1.tmp.mp4",    // a scene clip
		"thumb.tmp.jpg",      // a thumbnail
		"song.tmp.mp3",       // a music file mid-copy
		"media_x.png.tmp",    // a colour card
		"narr_001.part0.mp3", // a voice part from the free service
		"narr_002.part11.mp3",
		"font.woff2.part", // a font or download mid-copy
		".tmp-123456789",  // an atomic write that never reached its rename
	}
	keep := []string{
		"out.mp4", "out.mp4.key", "scene_1.mp4", "scene_1.mp4.key",
		"narr_001.mp3", "media_x.png", "project.json", "thumb.jpg",
	}
	for _, n := range append(append([]string{}, temp...), keep...) {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	st.sweepProject(&Project{dir: dir})

	for _, n := range temp {
		if _, err := os.Stat(filepath.Join(dir, n)); !os.IsNotExist(err) {
			t.Fatalf("temp file %s survived the sweep", n)
		}
	}
	for _, n := range keep {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Fatalf("finished file %s was swept: %v", n, err)
		}
	}
}

// The startup sweep is the only thing that can clean up after a SIGKILL, so it
// has to reach every project folder, the shared cache and the brand folder.
func TestStartupSweepCoversEveryFolder(t *testing.T) {
	root := t.TempDir()
	for _, sub := range []string{"projects/p1", "projects/p2", "cache", "brand", "music"} {
		dir := filepath.Join(root, sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "left.tmp.mp4"), []byte("half a clip"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := openStore(root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"projects/p1", "projects/p2", "cache", "brand", "music"} {
		if _, err := os.Stat(filepath.Join(st.dir, sub, "left.tmp.mp4")); !os.IsNotExist(err) {
			t.Fatalf("%s still holds a temp file after startup", sub)
		}
	}
}

// The sweep says what it freed, because on a phone the number is the reason the
// folder matters.
func TestSweepProjectLogsWhatItFreed(t *testing.T) {
	st := idleStore(t)
	dir := filepath.Join(st.dir, "projects", "p1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 2<<20) // 2 MiB
	if err := os.WriteFile(filepath.Join(dir, "out.tmp.mp4"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	p := &Project{ID: "p1", dir: dir}
	st.Projects["p1"] = p

	st.sweepProject(p)

	log := strings.Join(p.Log, "\n")
	if !strings.Contains(log, "اتنضف") || !strings.Contains(log, "ميجا") {
		t.Fatalf("the sweep did not say what it freed: %q", log)
	}
}
