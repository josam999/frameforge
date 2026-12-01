package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

// Settings is everything the dashboard settings page controls.
// API keys live here (data/settings.json on the user's device), never in chat.
type Settings struct {
	GeminiAPIKey      string `json:"gemini_api_key"`
	GeminiModel       string `json:"gemini_model"`
	PexelsAPIKey      string `json:"pexels_api_key"`
	PixabayAPIKey     string `json:"pixabay_api_key"`
	ElevenLabsAPIKey  string `json:"elevenlabs_api_key"`
	ElevenLabsVoiceID string `json:"elevenlabs_voice_id"`

	UseGemini     bool `json:"use_gemini"`
	UsePexels     bool `json:"use_pexels"`
	UsePixabay    bool `json:"use_pixabay"`
	FallbackVoice bool `json:"fallback_voice"`
	CacheEnabled  bool `json:"cache_enabled"`

	Transition         string  `json:"transition"`
	TransitionDuration float64 `json:"transition_duration"`
	Orientation        string  `json:"orientation"` // vertical | horizontal | square
	SfxEnabled         bool    `json:"sfx_enabled"`
	SfxVolume          float64 `json:"sfx_volume"`
	CaptionsEnabled    bool    `json:"captions_enabled"`
	CaptionFontSize    int     `json:"caption_font_size"`
	MusicPath          string  `json:"music_path"`
	MusicVolume        float64 `json:"music_volume"`
	MusicDuck          bool    `json:"music_duck"`
	MusicTrack         string  `json:"music_track"`
	DuckPreset         string  `json:"duck_preset"` // light | medium | strong

	PerformanceProfile string `json:"performance_profile"` // auto | low | high
}

func defaultSettings() Settings {
	return Settings{
		GeminiModel:        "gemini-2.0-flash",
		ElevenLabsVoiceID:  "21m00Tcm4TlvDq8ikWAM",
		UseGemini:          true,
		UsePexels:          true,
		UsePixabay:         true,
		FallbackVoice:      true,
		CacheEnabled:       true,
		Transition:         "fade",
		TransitionDuration: 0.6,
		Orientation:        "vertical",
		SfxEnabled:         true,
		SfxVolume:          0.5,
		CaptionsEnabled:    true,
		MusicVolume:        0.18,
		MusicDuck:          true,
		DuckPreset:         "medium",
		PerformanceProfile: "auto",
	}
}

func loadSettings(dir string) Settings {
	s := defaultSettings()
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func saveSettings(dir string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "settings.json"), b, 0o600)
}

// perfSpec maps the performance profile to concrete ffmpeg costs.
type perfSpec struct {
	maxH   int
	fps    int
	crf    int
	preset string
}

func (s Settings) perf() perfSpec {
	p := s.PerformanceProfile
	if p == "auto" {
		if runtime.NumCPU() >= 6 {
			p = "high"
		} else {
			p = "low"
		}
	}
	if p == "high" {
		return perfSpec{maxH: 1080, fps: 30, crf: 20, preset: "medium"}
	}
	return perfSpec{maxH: 720, fps: 24, crf: 26, preset: "veryfast"}
}

// frameSize resolves the output dimensions from orientation + profile.
func (s Settings) frameSize() (int, int) {
	pf := s.perf()
	switch s.Orientation {
	case "horizontal":
		if pf.maxH >= 1080 {
			return 1920, 1080
		}
		return 1280, 720
	case "square":
		return pf.maxH, pf.maxH
	default: // vertical
		if pf.maxH >= 1080 {
			return 1080, 1920
		}
		return 720, 1280
	}
}
