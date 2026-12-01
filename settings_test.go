package main

import "testing"

func TestMaskAndKeep(t *testing.T) {
	old := Settings{GeminiAPIKey: "AIzaSECRET1234", PexelsAPIKey: "pk"}
	m := old.masked()
	if m.GeminiAPIKey != maskPrefix+"1234" || m.PexelsAPIKey != maskPrefix {
		t.Fatalf("bad mask: %q %q", m.GeminiAPIKey, m.PexelsAPIKey)
	}
	m.PexelsAPIKey = "" // user cleared this one
	m.mergeSecrets(old)
	if m.GeminiAPIKey != "AIzaSECRET1234" || m.PexelsAPIKey != "" {
		t.Fatalf("merge wrong: %q %q", m.GeminiAPIKey, m.PexelsAPIKey)
	}
}

func TestNormalize(t *testing.T) {
	s := Settings{Transition: "nope", TransitionDuration: 99, Orientation: "x", SfxVolume: -1}
	s.normalize()
	if s.Transition != "fade" || s.TransitionDuration != 0.6 || s.Orientation != "vertical" || s.SfxVolume != 0.5 {
		t.Fatalf("not normalized: %+v", s)
	}
}

func TestPhoneProfile(t *testing.T) {
	s := defaultSettings()
	s.PerformanceProfile = "phone"
	if w, h := s.frameSize(); w != 480 || h != 854 {
		t.Fatalf("%d %d", w, h)
	}
	if s.perf().threads != 2 || s.perf().preset != "ultrafast" {
		t.Fatal("phone profile must cap threads")
	}
	s.normalize()
	if s.PerformanceProfile != "phone" {
		t.Fatal("phone must survive normalize")
	}
}
