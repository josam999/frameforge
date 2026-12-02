package app

import (
	"encoding/json"
	"errors"
	"frameforge/internal/ffx"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Style is the look-and-sound part of the settings that a template or saved
// preset can carry: format, transitions, captions, sound and voice. API keys,
// sources and the performance profile stay global.
type Style struct {
	Orientation        string        `json:"orientation"`
	Transition         string        `json:"transition"`
	TransitionDuration float64       `json:"transition_duration"`
	SfxEnabled         bool          `json:"sfx_enabled"`
	SfxVolume          float64       `json:"sfx_volume"`
	CaptionsEnabled    bool          `json:"captions_enabled"`
	CaptionFontSize    int           `json:"caption_font_size"`
	CaptionStyle       string        `json:"caption_style"`
	CaptionColor       string        `json:"caption_color"`
	CaptionHighlight   string        `json:"caption_highlight"`
	CaptionFont        string        `json:"caption_font"`
	CaptionExtra       *CaptionExtra `json:"caption_extra,omitempty"` // outline, box, position, animation; nil = global
	MusicTrack         string        `json:"music_track"`
	MusicVolume        float64       `json:"music_volume"`
	MusicDuck          bool          `json:"music_duck"`
	DuckPreset         string        `json:"duck_preset"`
	ElevenLabsVoiceID  string        `json:"elevenlabs_voice_id"`
}

// styleOf captures the style part of a Settings value.
func styleOf(s Settings) Style {
	return Style{
		Orientation: s.Orientation, Transition: s.Transition, TransitionDuration: s.TransitionDuration,
		SfxEnabled: s.SfxEnabled, SfxVolume: s.SfxVolume,
		CaptionsEnabled: s.CaptionsEnabled, CaptionFontSize: s.CaptionFontSize,
		CaptionStyle: s.CaptionStyle, CaptionColor: s.CaptionColor, CaptionHighlight: s.CaptionHighlight, CaptionFont: s.CaptionFont,
		CaptionExtra: extraOf(s),
		MusicTrack:   s.MusicTrack, MusicVolume: s.MusicVolume, MusicDuck: s.MusicDuck, DuckPreset: s.DuckPreset,
		ElevenLabsVoiceID: s.ElevenLabsVoiceID,
	}
}

// apply overlays the style onto a copy of the settings. MusicPath is cleared
// when the style names a library track, so the track actually plays.
func (st Style) apply(s Settings) Settings {
	s.Orientation, s.Transition, s.TransitionDuration = st.Orientation, st.Transition, st.TransitionDuration
	s.SfxEnabled, s.SfxVolume = st.SfxEnabled, st.SfxVolume
	s.CaptionsEnabled, s.CaptionFontSize = st.CaptionsEnabled, st.CaptionFontSize
	if st.CaptionStyle != "" { // styles saved before caption options existed keep the global look
		s.CaptionStyle, s.CaptionColor, s.CaptionHighlight, s.CaptionFont = st.CaptionStyle, st.CaptionColor, st.CaptionHighlight, st.CaptionFont
	}
	if st.CaptionExtra != nil {
		st.CaptionExtra.apply(&s)
	}
	s.MusicVolume, s.MusicDuck, s.DuckPreset = st.MusicVolume, st.MusicDuck, st.DuckPreset
	if st.MusicTrack != "" {
		s.MusicTrack, s.MusicPath = st.MusicTrack, ""
	}
	if st.ElevenLabsVoiceID != "" {
		s.ElevenLabsVoiceID = st.ElevenLabsVoiceID
	}
	s.normalize()
	return s
}

// Template is a built-in starting style.
type Template struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Info  string `json:"info"`
	Style Style  `json:"style"`
}

func builtinTemplates() []Template {
	return []Template{
		{"reels", "ريلز / تيك توك", "طولي 9:16، انتقالات سريعة، كابشن، صوت مؤثرات",
			Style{Orientation: "vertical", Transition: "slideup", TransitionDuration: 0.4,
				SfxEnabled: true, SfxVolume: 0.6, CaptionsEnabled: true, CaptionStyle: capWord, CaptionColor: "#FFFFFF", CaptionHighlight: "#FFD400",
				MusicVolume: 0.2, MusicDuck: true, DuckPreset: "medium"}},
		{"shorts", "يوتيوب شورتس", "طولي 9:16، انتقالات ناعمة، كابشن، موسيقى هادية",
			Style{Orientation: "vertical", Transition: "smoothleft", TransitionDuration: 0.5,
				SfxEnabled: true, SfxVolume: 0.4, CaptionsEnabled: true, CaptionStyle: capKaraoke, CaptionColor: "#FFFFFF", CaptionHighlight: "#00E5A0",
				MusicVolume: 0.15, MusicDuck: true, DuckPreset: "medium"}},
		{"explainer", "فيديو شرح (يوتيوب)", "أفقي 16:9، انتقالات هادية، موسيقى خفيفة تحت الصوت",
			Style{Orientation: "horizontal", Transition: "fade", TransitionDuration: 0.8,
				SfxEnabled: false, SfxVolume: 0.3, CaptionsEnabled: true, CaptionStyle: capBox, CaptionColor: "#FFFFFF", CaptionHighlight: "#FFD400",
				MusicVolume: 0.12, MusicDuck: true, DuckPreset: "strong"}},
		{"square", "مربع (إنستجرام)", "مربع 1:1، انتقالات ديسولف",
			Style{Orientation: "square", Transition: "dissolve", TransitionDuration: 0.5,
				SfxEnabled: true, SfxVolume: 0.4, CaptionsEnabled: true, CaptionStyle: capKaraoke, CaptionColor: "#FFFFFF", CaptionHighlight: "#FFD400",
				MusicVolume: 0.18, MusicDuck: true, DuckPreset: "light"}},
	}
}

func templateByID(id string) (Template, bool) {
	for _, t := range builtinTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return Template{}, false
}

// effective is the settings a project renders with: the global settings with
// the project's style (from a template or preset) on top.
func (st *Store) effective(p *Project) Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	if p.Style == nil {
		if p.Captions != nil {
			return p.Captions.apply(st.Settings)
		}
		return st.Settings
	}
	s := p.Style.apply(st.Settings)
	if p.Captions != nil {
		s = p.Captions.apply(s)
	}
	return s
}

// ---- saved presets (data/presets.json) ----

func (st *Store) presetsPath() string { return filepath.Join(st.dir, "presets.json") }

func (st *Store) loadPresets() map[string]Style {
	out := map[string]Style{}
	if b, err := os.ReadFile(st.presetsPath()); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

func cleanPresetName(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if n == "" || len([]rune(n)) > 40 {
		return "", errors.New("preset name must be 1-40 characters")
	}
	return n, nil
}

func (st *Store) savePreset(name string, s Style) error {
	name, err := cleanPresetName(name)
	if err != nil {
		return err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	all := st.loadPresets()
	all[name] = s
	b, _ := json.MarshalIndent(all, "", "  ")
	return ffx.WriteFileAtomic(st.presetsPath(), b, 0o644)
}

func (st *Store) deletePreset(name string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	all := st.loadPresets()
	if _, ok := all[name]; !ok {
		return errors.New("preset not found")
	}
	delete(all, name)
	b, _ := json.MarshalIndent(all, "", "  ")
	return ffx.WriteFileAtomic(st.presetsPath(), b, 0o644)
}

func (st *Store) presetNames() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	names := []string{}
	for n := range st.loadPresets() {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// styleFor resolves a template id or preset name to a style.
func (st *Store) styleFor(template, preset string) (*Style, error) {
	switch {
	case template != "":
		t, ok := templateByID(template)
		if !ok {
			return nil, errors.New("unknown template")
		}
		s := t.Style
		return &s, nil
	case preset != "":
		st.mu.Lock()
		s, ok := st.loadPresets()[preset]
		st.mu.Unlock()
		if !ok {
			return nil, errors.New("unknown preset")
		}
		return &s, nil
	}
	return nil, nil
}

// setStyle assigns a style to a project. A change of orientation drops the
// fetched footage, because stock search depends on it.
func (st *Store) setStyle(p *Project, s *Style, name string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if isWorking(p.Status) {
		return errBusy
	}
	before := st.Settings
	if p.Style != nil {
		before = p.Style.apply(st.Settings)
	}
	after := st.Settings
	if s != nil {
		after = s.apply(st.Settings)
	}
	if before.Orientation != after.Orientation {
		for _, sc := range p.Scenes {
			sc.Media, sc.MediaKind, sc.Source = "", "", ""
		}
	}
	p.Style, p.StyleName = s, name
	if p.Status == "done" {
		p.Status, p.Output, p.Subtitles = "draft", "", ""
	}
	st.saveProjectLocked(p)
	return nil
}
