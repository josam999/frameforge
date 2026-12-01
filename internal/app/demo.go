package app

import (
	"fmt"
	"path/filepath"
)

// SeedDemo creates one sample project with generated media so the dashboard
// can be explored before any API keys are set. Used with -demo.
func (st *Store) SeedDemo() {
	st.mu.Lock()
	empty := len(st.Projects) == 0
	st.mu.Unlock()
	if !empty {
		return
	}
	p, err := st.newProject("فيديو تجريبي عن القاهرة",
		"القاهرة مدينة مش بتنام أبداً\nمن الأزهر الشريف لكورنيش النيل\nكل شارع فيها بيحكي حكاية\nوفي الآخر بتفضل عايشة في قلبك")
	if err != nil {
		return
	}
	w, h := st.Settings.frameSize()
	type seed struct{ text, kw string }
	seeds := []seed{
		{"القاهرة مدينة مش بتنام أبداً", "cairo nile night"},
		{"من الأزهر الشريف لكورنيش النيل", "nile river boats"},
		{"كل شارع فيها بيحكي حكاية", "old cairo street"},
		{"وفي الآخر بتفضل عايشة في قلبك", "cairo skyline sunset"},
	}
	var scenes []*Scene
	for i, sd := range seeds {
		name := fmt.Sprintf("media_%03d.png", i)
		if err := colorCard(filepath.Join(p.dir, name), w, h, i); err != nil {
			continue
		}
		scenes = append(scenes, &Scene{
			Text: sd.text, Keywords: sd.kw,
			Media: name, MediaKind: "image", Duration: 3.5 + float64(i)*0.4,
		})
	}
	st.update(p, func() {
		p.Scenes = scenes
		p.Status = "draft"
		p.addLog("Gemini planned %d scenes", len(scenes))
		for i := range scenes {
			p.addLog("scene %d: image for %q", i+1, scenes[i].Keywords)
		}
		p.addLog("demo project ready: press run to render it with the colour cards (no API keys needed)")
	})
}
