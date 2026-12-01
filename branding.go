package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Branding: a logo watermark over the video plus a fixed intro and outro clip
// joined before and after it. It runs as a last pass on the finished render,
// so captions and music are already in. Config and files live in data/brand.

type Brand struct {
	Enabled   bool    `json:"enabled"`
	Position  string  `json:"position"`   // tl tr bl br
	SizePct   int     `json:"size_pct"`   // logo width as % of the video width
	Opacity   float64 `json:"opacity"`    // 0.1 - 1
	ImageSecs float64 `json:"image_secs"` // how long an image intro/outro shows
	Logo      string  `json:"logo,omitempty"`
	Intro     string  `json:"intro,omitempty"`
	Outro     string  `json:"outro,omitempty"`
}

func defaultBrand() Brand {
	return Brand{Enabled: true, Position: "br", SizePct: 14, Opacity: 0.85, ImageSecs: 2.5}
}

func (b *Brand) normalize() {
	switch b.Position {
	case "tl", "tr", "bl", "br":
	default:
		b.Position = "br"
	}
	if b.SizePct < 4 || b.SizePct > 50 {
		b.SizePct = 14
	}
	if b.Opacity < 0.1 || b.Opacity > 1 {
		b.Opacity = 0.85
	}
	if b.ImageSecs < 1 || b.ImageSecs > 10 {
		b.ImageSecs = 2.5
	}
}

func (st *Store) brandDir() string { return filepath.Join(st.dir, "brand") }

func (st *Store) loadBrand() Brand {
	b := defaultBrand()
	if raw, err := os.ReadFile(filepath.Join(st.brandDir(), "brand.json")); err == nil {
		json.Unmarshal(raw, &b)
	}
	b.normalize()
	for _, f := range []*string{&b.Logo, &b.Intro, &b.Outro} { // forget missing files
		if *f != "" {
			if _, err := os.Stat(filepath.Join(st.brandDir(), *f)); err != nil {
				*f = ""
			}
		}
	}
	return b
}

func (st *Store) saveBrand(b Brand) error {
	if err := os.MkdirAll(st.brandDir(), 0o755); err != nil {
		return err
	}
	raw, _ := json.MarshalIndent(b, "", "  ")
	return writeFileAtomic(filepath.Join(st.brandDir(), "brand.json"), raw, 0o644)
}

func (b Brand) active() bool { return b.Enabled && (b.Logo != "" || b.Intro != "" || b.Outro != "") }

func logoPos(pos string) (string, string) {
	const m = "main_w*0.03"
	const mv = "main_h*0.03"
	x, y := m, mv
	if pos == "tr" || pos == "br" {
		x = "main_w-overlay_w-" + m
	}
	if pos == "bl" || pos == "br" {
		y = "main_h-overlay_h-" + mv
	}
	return x, y
}

func audioStreams(path string) int {
	out, err := outputOf("ffprobe", "-v", "error", "-select_streams", "a", "-show_entries", "stream=index", "-of", "csv=p=0", path)
	if err != nil {
		return 0
	}
	return len(strings.Fields(out))
}

func isImageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif":
		return true
	}
	return false
}

// brandArgs builds the ffmpeg command that joins intro + main + outro and
// puts the logo on the main part. It returns the args and the intro length.
func brandArgs(dir string, b Brand, mainPath, outPath string, w, h, fps int) ([]string, float64) {
	args := []string{"-y"}
	type part struct {
		path   string
		image  bool
		secs   float64
		silent bool
		isMain bool
	}
	var parts []part
	if b.Intro != "" {
		p := filepath.Join(dir, b.Intro)
		pt := part{path: p, image: isImageFile(p), secs: b.ImageSecs}
		if !pt.image {
			pt.secs, _ = probeDuration(p)
			pt.silent = audioStreams(p) == 0
		}
		parts = append(parts, pt)
	}
	parts = append(parts, part{path: mainPath, isMain: true, secs: 0})
	if b.Outro != "" {
		p := filepath.Join(dir, b.Outro)
		pt := part{path: p, image: isImageFile(p), secs: b.ImageSecs}
		if !pt.image {
			pt.secs, _ = probeDuration(p)
			pt.silent = audioStreams(p) == 0
		}
		parts = append(parts, pt)
	}
	idx := 0
	var fc []string
	var concat strings.Builder
	introDur := 0.0
	norm := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,fps=%d,setsar=1,format=yuv420p", w, h, w, h, fps)
	aNorm := "aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo"
	for pi, pt := range parts {
		vi := idx
		if pt.image {
			args = append(args, "-loop", "1", "-t", fmt.Sprintf("%.3f", pt.secs), "-i", pt.path)
		} else {
			args = append(args, "-i", pt.path)
		}
		idx++
		vlabel := fmt.Sprintf("[v%d]", pi)
		chain := fmt.Sprintf("[%d:v]%s", vi, norm)
		if pt.isMain && b.Logo != "" {
			lg := idx
			args = append(args, "-loop", "1", "-i", filepath.Join(dir, b.Logo))
			idx++
			x, y := logoPos(b.Position)
			fc = append(fc, chain+"[base"+strconv.Itoa(pi)+"]")
			fc = append(fc, fmt.Sprintf("[%d:v]scale=%d*%d/100:-2,format=rgba,colorchannelmixer=aa=%.2f[lg]", lg, w, b.SizePct, b.Opacity))
			fc = append(fc, fmt.Sprintf("[base%d][lg]overlay=%s:%s:shortest=1%s", pi, x, y, vlabel))
		} else {
			fc = append(fc, chain+vlabel)
		}
		alabel := fmt.Sprintf("[a%d]", pi)
		if pt.image || pt.silent {
			sec := pt.secs
			args = append(args, "-f", "lavfi", "-t", fmt.Sprintf("%.3f", sec), "-i", "anullsrc=r=44100:cl=stereo")
			fc = append(fc, fmt.Sprintf("[%d:a]%s%s", idx, aNorm, alabel))
			idx++
		} else {
			fc = append(fc, fmt.Sprintf("[%d:a]%s%s", vi, aNorm, alabel))
		}
		concat.WriteString(vlabel + alabel)
		if pi == 0 && !pt.isMain {
			introDur = pt.secs
		}
	}
	fc = append(fc, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[vo][ao]", concat.String(), len(parts)))
	args = append(args, "-filter_complex", strings.Join(fc, ";"), "-map", "[vo]", "-map", "[ao]",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-c:a", "aac", "-b:a", "160k",
		"-movflags", "+faststart", outPath)
	return args, introDur
}

var srtTimeRe = regexp.MustCompile(`(\d\d):(\d\d):(\d\d),(\d\d\d)`)

// shiftSRT moves every cue later by secs.
func shiftSRT(text string, secs float64) string {
	return srtTimeRe.ReplaceAllStringFunc(text, func(m string) string {
		g := srtTimeRe.FindStringSubmatch(m)
		h, _ := strconv.Atoi(g[1])
		mi, _ := strconv.Atoi(g[2])
		s, _ := strconv.Atoi(g[3])
		ms, _ := strconv.Atoi(g[4])
		t := float64(h*3600+mi*60+s) + float64(ms)/1000 + secs
		return srtTime(t)
	})
}

// applyBranding brands outPath in place. Failures leave the plain video.
func (st *Store) applyBranding(p *Project, outPath string, s Settings) {
	st.mu.Lock()
	off := p.BrandOff
	st.mu.Unlock()
	b := st.loadBrand()
	if off || !b.active() {
		return
	}
	w, h := s.frameSize()
	tmp := filepath.Join(p.dir, "branded.tmp.mp4")
	args, introDur := brandArgs(st.brandDir(), b, outPath, tmp, w, h, s.perf().fps)
	if err := run("ffmpeg", args...); err != nil {
		os.Remove(tmp)
		st.update(p, func() { p.addLog("branding failed (%v), keeping the plain video", err) })
		return
	}
	if err := os.Rename(tmp, outPath); err != nil {
		st.update(p, func() { p.addLog("branding failed: %v", err) })
		return
	}
	if introDur > 0 && p.Subtitles != "" {
		sp := filepath.Join(p.dir, p.Subtitles)
		if raw, err := os.ReadFile(sp); err == nil {
			os.WriteFile(sp, []byte(shiftSRT(string(raw), introDur)), 0o644)
		}
	}
	st.update(p, func() { p.addLog("branding applied") })
}

const maxBrandBytes = 200 << 20

func registerBrandRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/brand", func(w http.ResponseWriter, r *http.Request) {
		b := st.loadBrand()
		writeJSON(w, map[string]interface{}{"brand": b, "files": map[string]string{
			"logo": fileURL(b.Logo), "intro": fileURL(b.Intro), "outro": fileURL(b.Outro)}})
	})
	mux.HandleFunc("GET /api/brand/file/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.PathValue("name"))
		if name == "brand.json" || strings.HasPrefix(name, ".") {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(st.brandDir(), name))
	})
	mux.HandleFunc("POST /api/brand/config", func(w http.ResponseWriter, r *http.Request) {
		cur := st.loadBrand()
		in := cur
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		in.Logo, in.Intro, in.Outro = cur.Logo, cur.Intro, cur.Outro // files change only through upload/delete
		in.normalize()
		if err := st.saveBrand(in); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, in)
	})
	mux.HandleFunc("POST /api/brand/upload", func(w http.ResponseWriter, r *http.Request) {
		kind := r.URL.Query().Get("kind")
		if kind != "logo" && kind != "intro" && kind != "outro" {
			http.Error(w, "kind must be logo, intro or outro", 400)
			return
		}
		ext := strings.ToLower(filepath.Ext(r.URL.Query().Get("name")))
		okExt := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true}
		if kind != "logo" {
			for _, e := range []string{".gif", ".mp4", ".mov", ".webm", ".mkv"} {
				okExt[e] = true
			}
		}
		if !okExt[ext] {
			http.Error(w, "unsupported file type", 400)
			return
		}
		if err := os.MkdirAll(st.brandDir(), 0o755); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		tmp := filepath.Join(st.brandDir(), ".upload-"+randID()+ext)
		f, err := os.Create(tmp)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		n, err := io.Copy(f, io.LimitReader(r.Body, maxBrandBytes+1))
		f.Close()
		if err == nil && (n == 0 || n > maxBrandBytes) {
			err = errors.New("file is empty or larger than 200 MB")
		}
		if err == nil { // must be real media
			// decode the first second: a file with only the right extension fails here
			if _, derr := outputOf("ffmpeg", "-v", "error", "-i", tmp, "-t", "1", "-f", "null", "-"); derr != nil {
				err = errors.New("this file is not a valid image or video")
			}
		}
		if err != nil {
			os.Remove(tmp)
			http.Error(w, err.Error(), 400)
			return
		}
		final := kind + ext
		b := st.loadBrand()
		old := map[string]string{"logo": b.Logo, "intro": b.Intro, "outro": b.Outro}[kind]
		if old != "" && old != final {
			os.Remove(filepath.Join(st.brandDir(), old))
		}
		if err := os.Rename(tmp, filepath.Join(st.brandDir(), final)); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		switch kind {
		case "logo":
			b.Logo = final
		case "intro":
			b.Intro = final
		default:
			b.Outro = final
		}
		st.saveBrand(b)
		writeJSON(w, b)
	})
	mux.HandleFunc("DELETE /api/brand/{kind}", func(w http.ResponseWriter, r *http.Request) {
		b := st.loadBrand()
		var f *string
		switch r.PathValue("kind") {
		case "logo":
			f = &b.Logo
		case "intro":
			f = &b.Intro
		case "outro":
			f = &b.Outro
		default:
			http.Error(w, "unknown kind", 400)
			return
		}
		if *f != "" {
			os.Remove(filepath.Join(st.brandDir(), *f))
		}
		*f = ""
		st.saveBrand(b)
		writeJSON(w, b)
	})
	mux.HandleFunc("POST /api/projects/{id}/brand", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "not found", 404)
			return
		}
		var in struct {
			Off bool `json:"off"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) { p.BrandOff = in.Off; return sc, nil })
		if err != nil {
			code := 400
			if errors.Is(err, errBusy) {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]bool{"off": in.Off})
	})
}

func fileURL(name string) string {
	if name == "" {
		return ""
	}
	return "/api/brand/file/" + name
}

func init() { extraRoutes = append(extraRoutes, registerBrandRoutes) }

// outputOf runs a command and returns its stdout.
func outputOf(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return string(out), err
}
