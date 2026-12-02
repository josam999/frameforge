package app

import "testing"

func TestRetiredGeminiModelIsReplaced(t *testing.T) {
	s := Settings{GeminiModel: "gemini-2.0-flash", ElevenLabsVoiceID: "21m00Tcm4TlvDq8ikWAM"}
	s.normalize()
	if s.GeminiModel != defaultGeminiModel {
		t.Fatalf("model = %q, want %q", s.GeminiModel, defaultGeminiModel)
	}
	if s.ElevenLabsVoiceID != defaultElevenVoice {
		t.Fatalf("voice = %q, want %q", s.ElevenLabsVoiceID, defaultElevenVoice)
	}
	s = Settings{GeminiModel: "gemini-3.5-flash", ElevenLabsVoiceID: "abc"}
	s.normalize()
	if s.GeminiModel != "gemini-3.5-flash" || s.ElevenLabsVoiceID != "abc" {
		t.Fatalf("custom values must be kept, got %q %q", s.GeminiModel, s.ElevenLabsVoiceID)
	}
}

func TestElevenPause(t *testing.T) {
	elevenPausedUntil.Store(0)
	if elevenPaused() {
		t.Fatal("should not start paused")
	}
	pauseEleven()
	defer elevenPausedUntil.Store(0)
	if !elevenPaused() {
		t.Fatal("should be paused after a 402")
	}
}
