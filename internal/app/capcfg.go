package app

// CaptionExtra holds the caption options a template or preset can carry on top
// of the basic ones in Style.
type CaptionExtra struct {
	OutlineColor string `json:"outline_color"`
	OutlineWidth int    `json:"outline_width"`
	BoxColor     string `json:"box_color"`
	BoxOpacity   int    `json:"box_opacity"`
	Position     string `json:"position"`
	Animation    string `json:"animation"`
	Uppercase    bool   `json:"uppercase"`
	Bold         bool   `json:"bold"`
}

func extraOf(s Settings) *CaptionExtra {
	return &CaptionExtra{
		OutlineColor: s.CaptionOutlineColor, OutlineWidth: s.CaptionOutlineWidth,
		BoxColor: s.CaptionBoxColor, BoxOpacity: s.CaptionBoxOpacity,
		Position: s.CaptionPosition, Animation: s.CaptionAnimation,
		Uppercase: s.CaptionUppercase, Bold: s.CaptionBold,
	}
}

func (e *CaptionExtra) apply(s *Settings) {
	s.CaptionOutlineColor, s.CaptionOutlineWidth = e.OutlineColor, e.OutlineWidth
	s.CaptionBoxColor, s.CaptionBoxOpacity = e.BoxColor, e.BoxOpacity
	s.CaptionPosition, s.CaptionAnimation = e.Position, e.Animation
	s.CaptionUppercase, s.CaptionBold = e.Uppercase, e.Bold
}

// CaptionCfg is the full caption look of one project. When a project has one it
// replaces the global caption settings for that project only.
type CaptionCfg struct {
	Style        string `json:"style"`
	Font         string `json:"font"`
	Size         int    `json:"size"`
	Color        string `json:"color"`
	Highlight    string `json:"highlight"`
	OutlineColor string `json:"outline_color"`
	OutlineWidth int    `json:"outline_width"`
	BoxColor     string `json:"box_color"`
	BoxOpacity   int    `json:"box_opacity"`
	Position     string `json:"position"`
	Animation    string `json:"animation"`
	Uppercase    bool   `json:"uppercase"`
	Bold         bool   `json:"bold"`
}

func captionOf(s Settings) CaptionCfg {
	return CaptionCfg{
		Style: s.CaptionStyle, Font: s.CaptionFont, Size: s.CaptionFontSize,
		Color: s.CaptionColor, Highlight: s.CaptionHighlight,
		OutlineColor: s.CaptionOutlineColor, OutlineWidth: s.CaptionOutlineWidth,
		BoxColor: s.CaptionBoxColor, BoxOpacity: s.CaptionBoxOpacity,
		Position: s.CaptionPosition, Animation: s.CaptionAnimation,
		Uppercase: s.CaptionUppercase, Bold: s.CaptionBold,
	}
}

// apply overlays the caption look onto a copy of the settings and normalizes it.
func (c *CaptionCfg) apply(s Settings) Settings {
	s.CaptionStyle, s.CaptionFont, s.CaptionFontSize = c.Style, c.Font, c.Size
	s.CaptionColor, s.CaptionHighlight = c.Color, c.Highlight
	s.CaptionOutlineColor, s.CaptionOutlineWidth = c.OutlineColor, c.OutlineWidth
	s.CaptionBoxColor, s.CaptionBoxOpacity = c.BoxColor, c.BoxOpacity
	s.CaptionPosition, s.CaptionAnimation = c.Position, c.Animation
	s.CaptionUppercase, s.CaptionBold = c.Uppercase, c.Bold
	s.normalize()
	return s
}

// capOptsOf turns settings into renderer options.
func capOptsOf(s Settings, w, h int, font string) capOpts {
	return capOpts{W: w, H: h, Style: s.CaptionStyle, Font: font, Size: s.CaptionFontSize,
		Color: s.CaptionColor, Highlight: s.CaptionHighlight,
		OutlineColor: s.CaptionOutlineColor, OutlineWidth: s.CaptionOutlineWidth,
		BoxColor: s.CaptionBoxColor, BoxOpacity: s.CaptionBoxOpacity,
		Position: s.CaptionPosition, Animation: s.CaptionAnimation,
		Uppercase: s.CaptionUppercase, Bold: s.CaptionBold, Configured: true}
}
