package app

import "testing"

func TestFirstUnusedSkipsClipsOtherScenesUse(t *testing.T) {
	links := []string{"a", "b", "c"}
	if got := firstUnused(links, map[string]bool{}); got != "a" {
		t.Fatalf("nothing used: got %q, want a", got)
	}
	if got := firstUnused(links, map[string]bool{"a": true}); got != "b" {
		t.Fatalf("a used: got %q, want b", got)
	}
	if got := firstUnused(links, map[string]bool{"a": true, "b": true}); got != "c" {
		t.Fatalf("a,b used: got %q, want c", got)
	}
}

func TestFirstUnusedFallsBackWhenAllUsed(t *testing.T) {
	links := []string{"a", "b"}
	if got := firstUnused(links, map[string]bool{"a": true, "b": true}); got != "a" {
		t.Fatalf("all used: got %q, want a (never empty)", got)
	}
	if got := firstUnused(nil, map[string]bool{}); got != "" {
		t.Fatalf("no results: got %q, want empty", got)
	}
}
