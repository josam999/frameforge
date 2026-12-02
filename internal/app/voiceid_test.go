package app

import (
	"strings"
	"testing"
)

func TestValidVoiceID(t *testing.T) {
	for id, want := range map[string]bool{
		"JBFqnCBsd6RMkjVDRZzb":      true,
		"":                          false,
		"abc":                       true,
		"../../x/y/z/12345":         false,
		strings.Repeat("A", 100000): false,
		"id with space 12345":       false,
	} {
		if got := validVoiceID(id); got != want {
			t.Errorf("validVoiceID(%.20q)=%v want %v", id, got, want)
		}
	}
}
