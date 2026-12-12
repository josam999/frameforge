package app

import (
	"encoding/json"
	"frameforge/internal/ffx"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Settings is everything the dashboard settings page controls.
// API keys live here (data/settings.json on the user's device), never in chat.
type Settings struct {
	GeminiAPIKey      string `json:"gemini_api_key"`
	OpenAICompat      bool   `json:"openai_compat"`   // OpenAI-compatible script provider (OpenAI, DeepSeek, OpenRouter, Groq, Ollama)
	OpenAIBaseURL     string `json:"openai_base_url"` // e.g. https://api.openai.com/v1
	OpenAIKey         string `json:"openai_key"`
	OpenAIModel       string `json:"openai_model"`
	AIFootage         bool   `json:"ai_footage"` // AI-generated clips (MiniMax), paid and slow: off by default
	MiniMaxKey        string `json:"minimax_key"`
	MiniMaxModel      string `json:"minimax_model"`
	InstagramToken    string `json:"instagram_token"`   // long-lived Graph API token
	InstagramUserID   string `json:"instagram_user_id"` // Instagram professional account id
	GeminiModel       string `json:"gemini_model"`
	PexelsAPIKey      string `json:"pexels_api_key"`
	PixabayAPIKey     string `json:"pixabay_api_key"`
	ElevenLabsAPIKey  string `json:"elevenlabs_api_key"`
	ElevenLabsVoiceID string `json:"elevenlabs_voice_id"`
	ElevenLabsModel   string `json:"elevenlabs_model"` // "" = best model the key supports

	YouTubeClientID     string `json:"youtube_client_id"`
	YouTubeClientSecret string `json:"youtube_client_secret"`
	YouTubeRefreshToken string `json:"youtube_refresh_token"`
	TikTokClientKey     string `json:"tiktok_client_key"`
	TikTokClientSecret  string `json:"tiktok_client_secret"`
	TikTokRefreshToken  string `json:"tiktok_refresh_token"`

	UseGemini     bool   `json:"use_gemini"`
	UseDirector   bool   `json:"use_director"` // smart director: per-scene roles, pacing and caption behaviour (on by default)
	UsePexels     bool   `json:"use_pexels"`
	UsePixabay    bool   `json:"use_pixabay"`
	EdgeTTS       bool   `json:"edge_tts"`   // free Microsoft voice (on by default)
	EdgeVoice     string `json:"edge_voice"` // "" = auto: Egyptian Arabic / English
	FallbackVoice bool   `json:"fallback_voice"`
	CacheEnabled  bool   `json:"cache_enabled"`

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
	CaptionStyle       string  `json:"caption_style"` // classic | karaoke | word | box
	CaptionColor       string  `json:"caption_color"`
	CaptionHighlight   string  `json:"caption_highlight"`
	CaptionFont        string  `json:"caption_font"` // font family, empty = automatic

	CaptionOutlineColor string `json:"caption_outline_color"`
	CaptionOutlineWidth int    `json:"caption_outline_width"` // 0-12
	CaptionBoxColor     string `json:"caption_box_color"`     // box style background
	CaptionBoxOpacity   int    `json:"caption_box_opacity"`   // 0-100
	CaptionPosition     string `json:"caption_position"`      // top | middle | bottom
	CaptionAnimation    string `json:"caption_animation"`     // auto | none | pop | fade | slide
	CaptionUppercase    bool   `json:"caption_uppercase"`
	CaptionBold         bool   `json:"caption_bold"`
	DuckPreset          string `json:"duck_preset"` // light | medium | strong

	VoicesByLang map[string]string `json:"voices_by_lang,omitempty"` // ElevenLabs voice per language code

	WatchDir     string `json:"watch_dir"`     // folder scanned for script files
	WatchEnabled bool   `json:"watch_enabled"` // pick up files dropped in WatchDir

	PerformanceProfile string `json:"performance_profile"` // auto | low | high
	MultiShot          bool   `json:"multi_shot"`          // several stock shots in a long scene
	KenBurns           bool   `json:"ken_burns"`           // slow zoom/pan on still pictures and cards
	MetaPack           bool   `json:"meta_pack"`           // title, description, hashtags and thumbnail per video
	BulkTopics         bool   `json:"bulk_topics"`         // topics list to finished videos (off by default)
	MultiFormat        bool   `json:"multi_format"`        // also render 16:9 and 1:1 copies (off by default)
	HWEncode           bool   `json:"hw_encode"`           // try a hardware H.264 encoder, fall back to software
}

func defaultSettings() Settings {
	return Settings{
		GeminiModel:         defaultGeminiModel,
		ElevenLabsVoiceID:   defaultElevenVoice,
		UseGemini:           true,
		UseDirector:         true,
		UsePexels:           true,
		UsePixabay:          true,
		EdgeTTS:             true,
		FallbackVoice:       true,
		CacheEnabled:        true,
		Transition:          "fade",
		TransitionDuration:  0.6,
		Orientation:         "vertical",
		SfxEnabled:          true,
		SfxVolume:           0.5,
		CaptionsEnabled:     true,
		MusicVolume:         0.18,
		MusicDuck:           true,
		DuckPreset:          "medium",
		CaptionStyle:        "karaoke",
		CaptionColor:        "#FFFFFF",
		CaptionHighlight:    "#FFD400",
		CaptionOutlineColor: "#000000",
		CaptionOutlineWidth: 3,
		CaptionBoxColor:     "#000000",
		CaptionBoxOpacity:   60,
		CaptionPosition:     "bottom",
		CaptionAnimation:    "auto",
		CaptionBold:         true,
		PerformanceProfile:  "auto",
		MultiShot:           true,
		KenBurns:            true,
		MetaPack:            true,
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
	return ffx.WriteFileAtomic(filepath.Join(dir, "settings.json"), b, 0o600)
}

// perfSpec maps the performance profile to concrete ffmpeg costs.
type perfSpec struct {
	maxH    int
	fps     int
	crf     int
	preset  string
	threads int // ffmpeg thread cap, 0 = ffmpeg default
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
	if p == "phone" { // Termux / low-memory devices
		return perfSpec{maxH: 480, fps: 20, crf: 28, preset: "ultrafast", threads: 2}
	}
	if p == "high" {
		return perfSpec{maxH: 1080, fps: 30, crf: 20, preset: "medium"}
	}
	return perfSpec{maxH: 720, fps: 24, crf: 26, preset: "veryfast"}
}

// intermediate is the encode used for the per-scene clips. They are encoded
// again by the main pass, so they are written fast (ultrafast) and nearly
// lossless (crf 16): the picture is compressed once with real care, not twice.
func (p perfSpec) intermediate() perfSpec {
	p.preset = "ultrafast"
	if p.crf > 16 {
		p.crf = 16
	}
	return p
}

// frameSize resolves the output dimensions from orientation + profile.
func (s Settings) frameSize() (int, int) {
	pf := s.perf()
	switch s.Orientation {
	case "horizontal":
		if pf.maxH <= 480 {
			return 854, 480
		}
		if pf.maxH >= 1080 {
			return 1920, 1080
		}
		return 1280, 720
	case "square":
		return pf.maxH, pf.maxH
	default: // vertical
		if pf.maxH <= 480 {
			return 480, 854
		}
		if pf.maxH >= 1080 {
			return 1080, 1920
		}
		return 720, 1280
	}
}

const maskPrefix = "••••"

// maskKey hides all but the last 4 characters of a secret.
func maskKey(k string) string {
	if k == "" {
		return ""
	}
	r := []rune(k)
	if len(r) <= 4 {
		return maskPrefix
	}
	return maskPrefix + string(r[len(r)-4:])
}

// masked is the copy of the settings sent to the browser: API keys never
// leave the device in clear text, even when the dashboard is opened from
// another device on the network.
func (s Settings) masked() Settings {
	s.GeminiAPIKey = maskKey(s.GeminiAPIKey)
	s.OpenAIKey = maskKey(s.OpenAIKey)
	s.MiniMaxKey = maskKey(s.MiniMaxKey)
	s.InstagramToken = maskKey(s.InstagramToken)
	s.PexelsAPIKey = maskKey(s.PexelsAPIKey)
	s.PixabayAPIKey = maskKey(s.PixabayAPIKey)
	s.ElevenLabsAPIKey = maskKey(s.ElevenLabsAPIKey)
	s.YouTubeClientSecret = maskKey(s.YouTubeClientSecret)
	s.YouTubeRefreshToken = maskKey(s.YouTubeRefreshToken)
	s.TikTokClientSecret = maskKey(s.TikTokClientSecret)
	s.TikTokRefreshToken = maskKey(s.TikTokRefreshToken)
	return s
}

// keepSecret returns the stored key when the browser sent the mask back
// unchanged, so saving the page does not wipe keys. An empty value clears it.
func keepSecret(sent, old string) string {
	if strings.HasPrefix(sent, maskPrefix) {
		return old
	}
	return strings.TrimSpace(sent)
}

// mergeSecrets applies keepSecret to every key field.
func (s *Settings) mergeSecrets(old Settings) {
	s.GeminiAPIKey = keepSecret(s.GeminiAPIKey, old.GeminiAPIKey)
	s.OpenAIKey = keepSecret(s.OpenAIKey, old.OpenAIKey)
	s.MiniMaxKey = keepSecret(s.MiniMaxKey, old.MiniMaxKey)
	s.InstagramToken = keepSecret(s.InstagramToken, old.InstagramToken)
	s.PexelsAPIKey = keepSecret(s.PexelsAPIKey, old.PexelsAPIKey)
	s.PixabayAPIKey = keepSecret(s.PixabayAPIKey, old.PixabayAPIKey)
	s.ElevenLabsAPIKey = keepSecret(s.ElevenLabsAPIKey, old.ElevenLabsAPIKey)
	s.YouTubeClientSecret = keepSecret(s.YouTubeClientSecret, old.YouTubeClientSecret)
	s.TikTokClientSecret = keepSecret(s.TikTokClientSecret, old.TikTokClientSecret)
	// refresh tokens are only ever set by the connect flow, never by the form
	s.YouTubeRefreshToken = old.YouTubeRefreshToken
	s.TikTokRefreshToken = old.TikTokRefreshToken
}

// mergeSettings applies the fields present in patch onto base, leaving every
// other field as it was.
func mergeSettings(base Settings, patch map[string]json.RawMessage) (Settings, error) {
	raw, err := json.Marshal(base)
	if err != nil {
		return base, err
	}
	var merged map[string]json.RawMessage
	if err := json.Unmarshal(raw, &merged); err != nil {
		return base, err
	}
	for k, v := range patch {
		merged[k] = v
	}
	raw, err = json.Marshal(merged)
	if err != nil {
		return base, err
	}
	var out Settings
	err = json.Unmarshal(raw, &out)
	return out, err
}

// normalize clamps values to ranges the pipeline can handle.
func (s *Settings) normalize() {
	if !transitions[s.Transition] {
		s.Transition = "fade"
	}
	if s.TransitionDuration < 0.2 || s.TransitionDuration > 3 {
		s.TransitionDuration = 0.6
	}
	switch s.Orientation {
	case "vertical", "horizontal", "square":
	default:
		s.Orientation = "vertical"
	}
	switch s.PerformanceProfile {
	case "auto", "low", "high", "phone":
	default:
		s.PerformanceProfile = "auto"
	}
	switch s.DuckPreset {
	case "light", "medium", "strong":
	default:
		s.DuckPreset = "medium"
	}
	switch s.CaptionStyle {
	case capClassic, capKaraoke, capWord, capBox:
	default:
		s.CaptionStyle = capKaraoke
	}
	if !hexColorRe.MatchString(s.CaptionColor) {
		s.CaptionColor = "#FFFFFF"
	}
	if !hexColorRe.MatchString(s.CaptionHighlight) {
		s.CaptionHighlight = "#FFD400"
	}
	s.CaptionFont = strings.TrimSpace(s.CaptionFont)
	if !hexColorRe.MatchString(s.CaptionOutlineColor) {
		s.CaptionOutlineColor = "#000000"
	}
	if !hexColorRe.MatchString(s.CaptionBoxColor) {
		s.CaptionBoxColor = "#000000"
	}
	if s.CaptionOutlineWidth < 0 || s.CaptionOutlineWidth > 12 {
		s.CaptionOutlineWidth = 3
	}
	if s.CaptionBoxOpacity < 0 || s.CaptionBoxOpacity > 100 {
		s.CaptionBoxOpacity = 60
	}
	switch s.CaptionPosition {
	case "top", "middle", "bottom":
	default:
		s.CaptionPosition = "bottom"
	}
	switch s.CaptionAnimation {
	case "auto", "none", "pop", "fade", "slide":
	default:
		s.CaptionAnimation = "auto"
	}
	s.SfxVolume = clampF(s.SfxVolume, 0, 2, 0.5)
	s.MusicVolume = clampF(s.MusicVolume, 0, 2, 0.18)
	if s.CaptionFontSize < 0 || s.CaptionFontSize > 200 {
		s.CaptionFontSize = 0
	}
	s.GeminiModel = strings.TrimSpace(s.GeminiModel)
	if s.GeminiModel == "" || retiredGeminiModels[s.GeminiModel] {
		s.GeminiModel = defaultGeminiModel
	}
	s.ElevenLabsVoiceID = strings.TrimSpace(s.ElevenLabsVoiceID)
	s.EdgeVoice = strings.TrimSpace(s.EdgeVoice)
	s.MiniMaxModel = strings.TrimSpace(s.MiniMaxModel)
	if s.MiniMaxModel == "" {
		s.MiniMaxModel = "T2V-01"
	}
	s.InstagramUserID = strings.TrimSpace(s.InstagramUserID)
	s.OpenAIBaseURL = strings.TrimSuffix(strings.TrimSpace(s.OpenAIBaseURL), "/")
	s.OpenAIModel = strings.TrimSpace(s.OpenAIModel)
	if s.OpenAIBaseURL != "" && !strings.HasPrefix(s.OpenAIBaseURL, "http://") && !strings.HasPrefix(s.OpenAIBaseURL, "https://") {
		s.OpenAIBaseURL = "https://" + s.OpenAIBaseURL
	}
	if s.ElevenLabsVoiceID != "" && !validVoiceID(s.ElevenLabsVoiceID) {
		s.ElevenLabsVoiceID = defaultElevenVoice
	}
	if s.ElevenLabsVoiceID == "21m00Tcm4TlvDq8ikWAM" { // Rachel: library voice, paid plans only through the API
		s.ElevenLabsVoiceID = defaultElevenVoice
	}
	s.ElevenLabsModel = strings.TrimSpace(s.ElevenLabsModel)
	s.MusicPath = strings.TrimSpace(s.MusicPath)
}

func clampF(v, lo, hi, def float64) float64 {
	if v != v || v < lo || v > hi { // NaN or out of range
		return def
	}
	return v
}

// validVoiceID accepts the short alphanumeric ids ElevenLabs hands out and
// rejects anything else, so a bad value never ends up inside a request URL.
func validVoiceID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
