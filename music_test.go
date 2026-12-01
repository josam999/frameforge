package main

import "testing"

func TestCleanMusicName(t *testing.T) {
	if n, err := cleanMusicName("../../etc/Song 1.MP3"); err != nil || n != "Song 1.MP3" {
		t.Fatalf("got %q %v", n, err)
	}
	if _, err := cleanMusicName("notes.txt"); err == nil {
		t.Fatal("txt must be rejected")
	}
}

func TestDuckPreset(t *testing.T) {
	if duckPreset("strong").ratio <= duckPreset("light").ratio {
		t.Fatal("strong must duck harder than light")
	}
	if duckPreset("").filter() != duckPreset("medium").filter() {
		t.Fatal("unknown preset falls back to medium")
	}
}
