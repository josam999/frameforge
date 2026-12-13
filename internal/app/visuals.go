package app

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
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
	resp, err := ffx.HTTPDo(req)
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

// pexelsSearchKeys tries each configured Pexels key in order.
func pexelsSearchKeys(kind, query, rawKeys string, vertical bool, used map[string]bool) (string, error) {
	var last error
	for _, key := range keyPool(rawKeys) {
		u, err := pexelsSearch(kind, query, key, vertical, used)
		if err == nil {
			return u, nil
		}
		last = err
	}
	return "", last
}

func pexelsSearch(kind, query, key string, vertical bool, used map[string]bool) (string, error) {
	orient := "landscape"
	if vertical {
		orient = "portrait"
	}
	if kind == "video" {
		u := fmt.Sprintf("https://api.pexels.com/videos/search?query=%s&per_page=8&orientation=%s",
			url.QueryEscape(query), orient)
		var r pexelsVideoResp
		if err := httpGetJSON(u, map[string]string{"Authorization": key}, &r); err != nil {
			return "", err
		}
		var links []string
		for _, v := range r.Videos {
			files := v.VideoFiles
			if len(files) == 0 {
				continue
			}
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
			links = append(links, files[0].Link)
		}
		return firstUnused(links, used), nil
	}
	u := fmt.Sprintf("https://api.pexels.com/v1/search?query=%s&per_page=8&orientation=%s",
		url.QueryEscape(query), orient)
	var r pexelsPhotoResp
	if err := httpGetJSON(u, map[string]string{"Authorization": key}, &r); err != nil {
		return "", err
	}
	var links []string
	for _, ph := range r.Photos {
		for _, k := range []string{"large2x", "large", "original"} {
			if v := ph.Src[k]; v != "" {
				links = append(links, v)
				break
			}
		}
	}
	return firstUnused(links, used), nil
}

// firstUnused returns the first link no other scene uses. When every result is
// already taken it returns the first one, so a scene is never left empty.
func firstUnused(links []string, used map[string]bool) string {
	for _, l := range links {
		if l != "" && !used[l] {
			return l
		}
	}
	for _, l := range links {
		if l != "" {
			return l
		}
	}
	return ""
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

// pixabaySearchKeys tries each configured Pixabay key in order.
func pixabaySearchKeys(kind, query, rawKeys string, used map[string]bool) (string, error) {
	var last error
	for _, key := range keyPool(rawKeys) {
		u, err := pixabaySearch(kind, query, key, used)
		if err == nil {
			return u, nil
		}
		last = err
	}
	return "", last
}

func pixabaySearch(kind, query, key string, used map[string]bool) (string, error) {
	if kind == "video" {
		u := fmt.Sprintf("https://pixabay.com/api/videos/?key=%s&q=%s&per_page=10",
			url.QueryEscape(key), url.QueryEscape(query))
		var r pixabayVideoResp
		if err := httpGetJSON(u, nil, &r); err != nil {
			return "", err
		}
		var links []string
		for _, h := range r.Hits {
			for _, size := range []string{"medium", "large", "small", "tiny"} {
				if v := h.Videos[size]; v.URL != "" {
					links = append(links, v.URL)
					break
				}
			}
		}
		return firstUnused(links, used), nil
	}
	u := fmt.Sprintf("https://pixabay.com/api/?key=%s&q=%s&per_page=10&image_type=photo",
		url.QueryEscape(key), url.QueryEscape(query))
	var r pixabayPhotoResp
	if err := httpGetJSON(u, nil, &r); err != nil {
		return "", err
	}
	var links []string
	for _, h := range r.Hits {
		if h.LargeImageURL != "" {
			links = append(links, h.LargeImageURL)
		} else {
			links = append(links, h.WebformatURL)
		}
	}
	return firstUnused(links, used), nil
}

// fetchSceneAsset fills one scene's Media: stock video first, then photo,
// then a generated color card. Uses the shared cache when enabled.
func (st *Store) fetchSceneAssetMain(p *Project, sc *Scene) {
	s := st.effective(p)
	_, h := s.frameSize()
	vertical := h > 0 && s.Orientation == "vertical"
	if sc.Keywords == "" {
		sc.Keywords = keywordsOf(sc.Text)
	}
	// Stock search needs English tags; a scene planned without the AI carries
	// Arabic keywords that would otherwise find nothing.
	search := sc.Keywords
	if !hasLatin(search) {
		if en, err := st.tr.get(search); en != "" {
			st.update(p, func() { p.addLog("كلمات المشهد %q اتبحث عنها بـ %q", sc.Keywords, en) })
			search = en
		} else if err != nil {
			// say it out loud: the search then runs on Arabic keywords, finds
			// nothing, and the scene becomes a colour card
			st.update(p, func() {
				p.addLog("تعذّر ترجمة كلمات مشهد %q (%v): البحث هيتم بالعربي وممكن مفيش لقطة", sc.Keywords, err)
			})
		}
	}
	ext := ".mp4"
	var link, kind string

	// Clips other scenes already use, so this scene takes the next search result.
	used := map[string]bool{}
	st.mu.Lock()
	for _, o := range p.Scenes {
		if o != sc && o.Source != "" {
			used[o.Source] = true
			for _, x := range o.ExtraSrc {
				used[x] = true
			}
		}
	}
	st.mu.Unlock()

	type source struct {
		name string
		kind string
		get  func() (string, error)
	}
	var sources []source
	if aiFootageConfigured(s) {
		sources = append(sources,
			source{"minimax", "video", func() (string, error) { return minimaxVideo(search, s.MiniMaxKey, s.MiniMaxModel) }})
	}
	if s.UsePexels && s.PexelsAPIKey != "" {
		sources = append(sources,
			source{"pexels", "video", func() (string, error) { return pexelsSearchKeys("video", search, s.PexelsAPIKey, vertical, used) }},
			source{"pexels", "photo", func() (string, error) { return pexelsSearchKeys("photo", search, s.PexelsAPIKey, vertical, used) }})
	}
	if s.UsePixabay && s.PixabayAPIKey != "" {
		sources = append(sources,
			source{"pixabay", "video", func() (string, error) { return pixabaySearchKeys("video", search, s.PixabayAPIKey, used) }},
			source{"pixabay", "photo", func() (string, error) { return pixabaySearchKeys("photo", search, s.PixabayAPIKey, used) }})
	}

	for _, src := range sources {
		u, err := src.get()
		if err != nil {
			st.update(p, func() { p.addLog("بحث %s %s فشل: %v", src.name, src.kind, err) })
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
		sc.ID = ffx.RandID()
	}
	sc.Source = link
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
			st.update(p, func() { p.addLog("المشهد %d: مفيش صورة ولا لقطة", idx+1) })
			return
		}
		st.update(p, func() {
			sc.Media, sc.MediaKind = name, "image"
			p.use().GeneratedCards++
			p.addLog("المشهد %d: كارت لون (مفيش لقطة لـ %q)", idx+1, sc.Keywords)
		})
		return
	}

	dest := filepath.Join(p.dir, name)
	cached := ""
	if s.CacheEnabled {
		sum := sha1.Sum([]byte(link))
		cached = filepath.Join(st.dir, "cache", hex.EncodeToString(sum[:])+ext)
		if _, err := os.Stat(cached); err == nil {
			if err := ffx.CopyFile(cached, dest); err == nil {
				st.update(p, func() {
					sc.Media, sc.MediaKind = name, kind
					if kind == "video" {
						p.use().StockClips++
					} else {
						p.use().StockPhotos++
					}
					p.addLog("المشهد %d: %s %s (من الكاش)", idx+1, kindArabic(kind), sc.Keywords)
				})
				return
			}
		}
	}
	if err := ffx.Download(link, dest); err != nil {
		st.update(p, func() { p.addLog("المشهد %d: التنزيل فشل: %v", idx+1, err) })
		return
	}
	if cached != "" {
		ffx.CopyFile(dest, cached)
	}
	st.update(p, func() {
		sc.Media, sc.MediaKind = name, kind
		if kind == "video" {
			p.use().StockClips++
		} else {
			p.use().StockPhotos++
		}
		p.addLog("المشهد %d: %s لـ %q", idx+1, kindArabic(kind), sc.Keywords)
	})
}

func colorCard(path string, w, h, index int) error {
	color := palette[index%len(palette)]
	return ffx.Run("ffmpeg", "-y", "-f", "lavfi",
		"-i", fmt.Sprintf("color=c=%s:s=%dx%d:d=1:r=30", color, w, h),
		"-frames:v", "1", path)
}

// kindArabic is the word a person reads in the log. The internal kind stays
// English: it is stored on the scene and read back by the pipeline.
func kindArabic(kind string) string {
	switch kind {
	case "video":
		return "فيديو"
	case "photo":
		return "صورة"
	}
	return kind
}
