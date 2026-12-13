package app

import (
	"os"
	"path/filepath"
	"strings"
)

var variantNames = map[string]string{"horizontal": "16:9", "square": "1:1", "vertical": "9:16"}

// makeVariants queues a copy of a finished project in the other formats. The
// copy starts with the same pictures and narration files, so the cached steps
// are reused and only the clips and the final pass render again.
func (st *Store) makeVariants(p *Project) {
	s := st.effective(p)
	for _, o := range []string{"vertical", "horizontal", "square"} {
		if o == s.Orientation {
			continue
		}
		if err := st.makeVariant(p, s, o); err != nil {
			// one format failing must not stop the other one
			st.update(p, func() { p.addLog("النسخة %s: %v", variantNames[o], err) })
		}
	}
}

func (st *Store) makeVariant(p *Project, s Settings, orientation string) error {
	v, err := st.newProject(p.Title+" ("+variantNames[orientation]+")", p.Script)
	if err != nil {
		return err
	}
	// files that are reusable as they are: stock media and narration with their cache keys
	entries, _ := os.ReadDir(p.dir)
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !(strings.HasPrefix(n, "media_") || strings.HasPrefix(n, "narr_")) {
			continue
		}
		copyFileSimple(filepath.Join(p.dir, n), filepath.Join(v.dir, n))
	}
	sty := styleOf(s)
	sty.Orientation = orientation
	st.mu.Lock()
	for _, sc := range p.Scenes {
		c := *sc
		c.Extra = append([]string(nil), sc.Extra...)
		c.ExtraSrc = append([]string(nil), sc.ExtraSrc...)
		c.narration = ""
		v.Scenes = append(v.Scenes, &c)
	}
	v.Style, v.StyleName = &sty, variantNames[orientation]
	v.Captions, v.BrandOff, v.MoodMusic, v.Lang, v.Variant = p.Captions, p.BrandOff, p.MoodMusic, p.Lang, true
	st.saveProjectLocked(v)
	st.mu.Unlock()
	st.update(p, func() { p.addLog("النسخة %s اتضافت للطابور", variantNames[orientation]) })
	return st.enqueue(v)
}

func copyFileSimple(src, dst string) {
	b, err := os.ReadFile(src)
	if err != nil {
		return
	}
	os.WriteFile(dst, b, 0o644)
}
