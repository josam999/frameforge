package app

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"frameforge/internal/ffx"
)

// fetchSceneAsset fills one scene's Media, and, when several shots are on and
// the scene is long enough, a few extra stock videos for it.
func (st *Store) fetchSceneAsset(p *Project, sc *Scene) {
	st.fetchSceneAssetMain(p, sc)
	s := st.effective(p)
	st.mu.Lock()
	video := sc.MediaKind == "video"
	text := sc.Text
	st.mu.Unlock()
	if !s.MultiShot || !video {
		return
	}
	if n := extraShotCount(estimateDuration(text)); n > 0 {
		st.fetchExtraShots(p, sc, s, n)
	}
}

// extraShotCount is how many extra stock videos a scene of about d seconds
// gets: none under 4.5 s, one up to 8 s, two beyond (a cut every 2 to 3 s).
func extraShotCount(d float64) int {
	switch {
	case d < 4.5:
		return 0
	case d < 8:
		return 1
	}
	return 2
}

func (st *Store) fetchExtraShots(p *Project, sc *Scene, s Settings, count int) {
	_, h := s.frameSize()
	vertical := h > 0 && s.Orientation == "vertical"
	used := map[string]bool{}
	st.mu.Lock()
	for _, o := range p.Scenes {
		if o.Source != "" {
			used[o.Source] = true
		}
		for _, x := range o.ExtraSrc {
			used[x] = true
		}
	}
	idx := 0
	for i, o := range p.Scenes {
		if o == sc {
			idx = i
		}
	}
	id := sc.ID
	kw := sc.Keywords
	sc.Extra, sc.ExtraSrc = nil, nil
	st.mu.Unlock()

	type src struct {
		name string
		get  func() (string, error)
	}
	var srcs []src
	if s.UsePexels && s.PexelsAPIKey != "" {
		srcs = append(srcs, src{"pexels", func() (string, error) { return pexelsSearchKeys("video", kw, s.PexelsAPIKey, vertical, used) }})
	}
	if s.UsePixabay && s.PixabayAPIKey != "" {
		srcs = append(srcs, src{"pixabay", func() (string, error) { return pixabaySearchKeys("video", kw, s.PixabayAPIKey, used) }})
	}
	for j := 0; j < count; j++ {
		link := ""
		for _, sr := range srcs {
			u, err := sr.get()
			if err != nil {
				st.update(p, func() { p.addLog("المشهد %d: بحث اللقطة الإضافية فشل: %v", idx+1, err) })
				continue
			}
			if u != "" {
				link = u
				break
			}
		}
		if link == "" {
			return
		}
		used[link] = true
		name := fmt.Sprintf("media_%s_x%d.mp4", id, j+1)
		dest := filepath.Join(p.dir, name)
		cached := ""
		ok := false
		if s.CacheEnabled {
			sum := sha1.Sum([]byte(link))
			cached = filepath.Join(st.dir, "cache", hex.EncodeToString(sum[:])+".mp4")
			if _, err := os.Stat(cached); err == nil && ffx.CopyFile(cached, dest) == nil {
				ok = true
			}
		}
		if !ok {
			if err := ffx.Download(link, dest); err != nil {
				st.update(p, func() { p.addLog("المشهد %d: تنزيل اللقطة الإضافية فشل: %v", idx+1, err) })
				return
			}
			if cached != "" {
				ffx.CopyFile(dest, cached)
			}
		}
		st.update(p, func() {
			sc.Extra = append(sc.Extra, name)
			sc.ExtraSrc = append(sc.ExtraSrc, link)
			p.use().StockClips++
			p.addLog("المشهد %d: لقطة إضافية %d لـ %q", idx+1, j+1, kw)
		})
	}
}
