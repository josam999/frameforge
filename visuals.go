package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var stopwords = map[string]bool{
	"the": true, "a": true, "an": true, "and": true, "or": true, "of": true,
	"to": true, "in": true, "on": true, "for": true, "with": true, "at": true,
	"by": true, "from": true, "as": true, "is": true, "are": true, "was": true,
	"were": true, "be": true, "been": true, "this": true, "that": true,
	"it": true, "its": true, "into": true, "about": true, "over": true,
	"في": true, "من": true, "على": true, "إلى": true, "الى": true, "عن": true,
	"أن": true, "ان": true, "إن": true, "هذا": true, "هذه": true, "ذلك": true,
	"التي": true, "الذي": true, "هو": true, "هي": true, "كان": true,
	"كانت": true, "مع": true, "ثم": true, "أو": true, "او": true, "لا": true,
	"لم": true, "لن": true, "قد": true, "بعد": true, "قبل": true, "عند": true,
	"كل": true, "بين": true, "حتى": true, "كما": true, "لكن": true,
}

var wordRe = regexp.MustCompile(`[A-Za-z\p{Arabic}]{3,}`)

var palette = []string{"0x1a2a6c", "0x134e5e", "0x3a1c71", "0x0f3443", "0x4b1248", "0x203a43"}

// keywordsOf pulls up to 4 content words from a line for footage search.
func keywordsOf(text string) string {
	words := wordRe.FindAllString(text, -1)
	var keep []string
	for _, w := range words {
		if !stopwords[strings.ToLower(w)] {
			keep = append(keep, w)
		}
		if len(keep) == 4 {
			break
		}
	}
	if len(keep) == 0 {
		return "abstract background"
	}
	return strings.Join(keep, " ")
}

func httpGetJSON(u string, headers map[string]string, out interface{}) error {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpDo(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

type pexelsVideoResp struct {
	Videos []struct {
		VideoFiles []struct {
			Link  string `json:"link"`
			Width int    `json:"width"`
		} `json:"video_files"`
	} `json:"videos"`
}

type pexelsPhotoResp struct {
	Photos []struct {
		Src map[string]string `json:"src"`
	} `json:"photos"`
}

func pexelsSearch(kind, query, key string, vertical bool) (string, error) {
	orient := "landscape"
	if vertical {
		orient = "portrait"
	}
	if kind == "video" {
		u := fmt.Sprintf("https://api.pexels.com/videos/search?query=%s&per_page=1&orientation=%s",
			url.QueryEscape(query), orient)
		var r pexelsVideoResp
		if err := httpGetJSON(u, map[string]string{"Authorization": key}, &r); err != nil {
			return "", err
		}
		if len(r.Videos) == 0 || len(r.Videos[0].VideoFiles) == 0 {
			return "", nil
		}
		files := r.Videos[0].VideoFiles
		sort.Slice(files, func(a, b int) bool {
			da, db := files[a].Width-1280, files[b].Width-1280
			if da < 0 {
				da = -da
			}
			if db < 0 {
				db = -db
			}
			return da < db
		})
		return files[0].Link, nil
	}
	u := fmt.Sprintf("https://api.pexels.com/v1/search?query=%s&per_page=1&orientation=%s",
		url.QueryEscape(query), orient)
	var r pexelsPhotoResp
	if err := httpGetJSON(u, map[string]string{"Authorization": key}, &r); err != nil {
		return "", err
	}
	if len(r.Photos) == 0 {
		return "", nil
	}
	for _, k := range []string{"large2x", "large", "original"} {
		if v := r.Photos[0].Src[k]; v != "" {
			return v, nil
		}
	}
	return "", nil
}

type pixabayVideoResp struct {
	Hits []struct {
		Videos map[string]struct {
			URL string `json:"url"`
		} `json:"videos"`
	} `json:"hits"`
}

type pixabayPhotoResp struct {
	Hits []struct {
		LargeImageURL string `json:"largeImageURL"`
		WebformatURL  string `json:"webformatURL"`
	} `json:"hits"`
}

func pixabaySearch(kind, query, key string) (string, error) {
	if kind == "video" {
		u := fmt.Sprintf("https://pixabay.com/api/videos/?key=%s&q=%s&per_page=3",
			url.QueryEscape(key), url.QueryEscape(query))
		var r pixabayVideoResp
		if err := httpGetJSON(u, nil, &r); err != nil {
			return "", err
		}
		if len(r.Hits) == 0 {
			return "", nil
		}
		for _, size := range []string{"medium", "large", "small", "tiny"} {
			if v := r.Hits[0].Videos[size]; v.URL != "" {
				return v.URL, nil
			}
		}
		return "", nil
	}
	u := fmt.Sprintf("https://pixabay.com/api/?key=%s&q=%s&per_page=3&image_type=photo",
		url.QueryEscape(key), url.QueryEscape(query))
	var r pixabayPhotoResp
	if err := httpGetJSON(u, nil, &r); err != nil {
		return "", err
	}
	if len(r.Hits) == 0 {
		return "", nil
	}
	if v := r.Hits[0].LargeImageURL; v != "" {
		return v, nil
	}
	return r.Hits[0].WebformatURL, nil
}

func download(link, path string) error {
	dreq, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return err
	}
	resp, err := httpDo(dreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// fetchSceneAsset fills one scene's Media: stock video first, then photo,
// then a generated color card. Uses the shared cache when enabled.
func (st *Store) fetchSceneAsset(p *Project, sc *Scene) {
	s := st.effective(p)
	_, h := s.frameSize()
	vertical := h > 0 && s.Orientation == "vertical"
	if sc.Keywords == "" {
		sc.Keywords = keywordsOf(sc.Text)
	}
	ext := ".mp4"
	var link, kind string

	type source struct {
		name string
		kind string
		get  func() (string, error)
	}
	var sources []source
	if s.UsePexels && s.PexelsAPIKey != "" {
		sources = append(sources,
			source{"pexels", "video", func() (string, error) { return pexelsSearch("video", sc.Keywords, s.PexelsAPIKey, vertical) }},
			source{"pexels", "photo", func() (string, error) { return pexelsSearch("photo", sc.Keywords, s.PexelsAPIKey, vertical) }})
	}
	if s.UsePixabay && s.PixabayAPIKey != "" {
		sources = append(sources,
			source{"pixabay", "video", func() (string, error) { return pixabaySearch("video", sc.Keywords, s.PixabayAPIKey) }},
			source{"pixabay", "photo", func() (string, error) { return pixabaySearch("photo", sc.Keywords, s.PixabayAPIKey) }})
	}

	for _, src := range sources {
		u, err := src.get()
		if err != nil {
			st.update(p, func() { p.addLog("%s %s search failed: %v", src.name, src.kind, err) })
			continue
		}
		if u == "" {
			continue
		}
		link, kind = u, src.kind
		if kind == "photo" {
			ext = ".jpg"
		}
		break
	}

	st.mu.Lock()
	if sc.ID == "" {
		sc.ID = randID()
	}
	tag := sc.ID
	idx := 0
	for i, x := range p.Scenes {
		if x == sc {
			idx = i
			break
		}
	}
	st.mu.Unlock()
	name := fmt.Sprintf("media_%s%s", tag, ext)

	if link == "" {
		// color card fallback
		w, hh := s.frameSize()
		name = fmt.Sprintf("media_%s.png", tag)
		if err := colorCard(filepath.Join(p.dir, name), w, hh, idx); err != nil {
			st.update(p, func() { p.addLog("scene %d: no media found", idx+1) })
			return
		}
		st.update(p, func() {
			sc.Media, sc.MediaKind = name, "image"
			p.use().GeneratedCards++
			p.addLog("scene %d: color card (no stock hit for %q)", idx+1, sc.Keywords)
		})
		return
	}

	dest := filepath.Join(p.dir, name)
	cached := ""
	if s.CacheEnabled {
		sum := sha1.Sum([]byte(link))
		cached = filepath.Join(st.dir, "cache", hex.EncodeToString(sum[:])+ext)
		if _, err := os.Stat(cached); err == nil {
			if err := copyFile(cached, dest); err == nil {
				st.update(p, func() {
					sc.Media, sc.MediaKind = name, kind
					if kind == "video" {
						p.use().StockClips++
					} else {
						p.use().StockPhotos++
					}
					p.addLog("scene %d: %s %s (cache)", idx+1, kind, sc.Keywords)
				})
				return
			}
		}
	}
	if err := download(link, dest); err != nil {
		st.update(p, func() { p.addLog("scene %d: download failed: %v", idx+1, err) })
		return
	}
	if cached != "" {
		copyFile(dest, cached)
	}
	st.update(p, func() {
		sc.Media, sc.MediaKind = name, kind
		if kind == "video" {
			p.use().StockClips++
		} else {
			p.use().StockPhotos++
		}
		p.addLog("scene %d: %s for %q", idx+1, kind, sc.Keywords)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func colorCard(path string, w, h, index int) error {
	color := palette[index%len(palette)]
	return run("ffmpeg", "-y", "-f", "lavfi",
		"-i", fmt.Sprintf("color=c=%s:s=%dx%d:d=1:r=30", color, w, h),
		"-frames:v", "1", path)
}
