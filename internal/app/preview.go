package app

import (
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Fast preview: a silent, low-resolution clip of one scene or of the whole
// video, so the user can check footage and timing before the full render.
// It never calls the voice provider and never changes the project's status.

const previewShortSide = 360

func previewSize(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 360, 640
	}
	var pw, ph int
	if w <= h {
		pw, ph = previewShortSide, h*previewShortSide/w
	} else {
		ph, pw = previewShortSide, w*previewShortSide/h
	}
	return pw &^ 1, ph &^ 1 // x264 needs even sizes
}

func previewDur(sc *Scene) float64 {
	d := sc.Duration
	if d <= 0 {
		d = estimateDuration(sc.Text)
	}
	d += 0.35
	if d < 3 {
		d = 3
	}
	if sc.Length > d {
		d = sc.Length
	}
	return d
}

// previewClip renders scene i to preview_NNN.mp4 and returns the file name.
func (st *Store) previewClip(p *Project, i int) (string, error) {
	st.mu.Lock()
	if isWorking(p.Status) {
		st.mu.Unlock()
		return "", errBusy
	}
	if i < 0 || i >= len(p.Scenes) {
		st.mu.Unlock()
		return "", errors.New("مفيش مشهد بالرقم ده: حدّث الصفحة وجرب تاني")
	}
	sc := p.Scenes[i]
	needMedia := sc.Media == ""
	st.mu.Unlock()

	if needMedia {
		st.fetchSceneAsset(p, sc)
		st.mu.Lock()
		st.saveProjectLocked(p)
		st.mu.Unlock()
	}
	if sc.Media == "" {
		return "", errors.New("المشهد ده لسه مفيش له لقطة: دوس إعادة البحث أو شغّل المشروع يجيبها")
	}
	s := st.effective(p)
	ffx.SetThreads(s.perf().threads)
	w, h := previewSize(s.frameSize())
	dur := previewDur(sc)
	name := fmt.Sprintf("preview_%03d.mp4", i)
	out := filepath.Join(p.dir, name)
	media := filepath.Join(p.dir, sc.Media)
	vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,fps=15,setsar=1,format=yuv420p", w, h, w, h)
	args := []string{"-y"}
	if sc.MediaKind == "video" {
		vf += fmt.Sprintf(",tpad=stop_mode=clone:stop_duration=%.3f", dur)
		ss := 0.0
		if md, err := ffx.ProbeDuration(media); err == nil && md > dur {
			ss = (md - dur) / 2
		}
		args = append(args, "-ss", fmt.Sprintf("%.3f", ss), "-i", media)
	} else {
		args = append(args, "-loop", "1", "-i", media)
	}
	args = append(args, "-t", fmt.Sprintf("%.3f", dur), "-vf", vf, "-an",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "30", "-movflags", "+faststart", out)
	if err := ffx.Run("ffmpeg", args...); err != nil {
		return "", err
	}
	return name, nil
}

// previewAll renders every scene quickly and joins them into preview.mp4.
func (st *Store) previewAll(p *Project) (string, error) {
	st.mu.Lock()
	n := len(p.Scenes)
	st.mu.Unlock()
	if n == 0 {
		return "", errors.New("المشروع لسه مفيش فيه مشاهد: شغّله مرة أو ضيف مشاهد")
	}
	var list strings.Builder
	for i := 0; i < n; i++ {
		name, err := st.previewClip(p, i)
		if err != nil {
			return "", fmt.Errorf("scene %d: %w", i+1, err)
		}
		list.WriteString("file '" + filepath.Join(p.dir, name) + "'\n")
	}
	listPath := filepath.Join(p.dir, "preview_list.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return "", err
	}
	out := filepath.Join(p.dir, "preview.mp4")
	if err := ffx.Run("ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", listPath,
		"-c", "copy", "-movflags", "+faststart", out); err != nil {
		return "", err
	}
	return "preview.mp4", nil
}

func registerPreviewRoutes(mux *http.ServeMux, st *Store) {
	reply := func(w http.ResponseWriter, p *Project, name string, err error) {
		if err != nil {
			code := 400
			if errors.Is(err, errBusy) {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]string{"url": "/files/" + p.ID + "/" + name})
	}
	mux.HandleFunc("POST /api/projects/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		name, err := st.previewAll(p)
		reply(w, p, name, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/preview", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		i, err := strconv.Atoi(r.PathValue("i"))
		if !ok || err != nil {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		name, perr := st.previewClip(p, i)
		reply(w, p, name, perr)
	})
}
