package app

import (
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxUploadMedia = 500 << 20

var (
	uploadVideoExts = map[string]bool{".mp4": true, ".mov": true, ".webm": true, ".mkv": true, ".m4v": true}
	uploadImageExts = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true}
)

// mediaKindOf returns "video" or "image" for an allowed file name.
func mediaKindOf(name string) (string, string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case uploadVideoExts[ext]:
		return "video", ext, nil
	case uploadImageExts[ext]:
		return "image", ext, nil
	}
	return "", "", errors.New("استخدم mp4 أو mov أو webm أو mkv أو m4v أو jpg أو png أو webp")
}

// attachMedia stores the user's own clip or image as the scene's media.
func (st *Store) attachMedia(p *Project, i int, name string, r io.Reader) error {
	kind, ext, err := mediaKindOf(name)
	if err != nil {
		return err
	}
	st.mu.Lock()
	if isWorking(p.Status) {
		st.mu.Unlock()
		return errBusy
	}
	if i < 0 || i >= len(p.Scenes) {
		st.mu.Unlock()
		return errors.New("المشهد مش موجود: حدّث الصفحة (F5) وجرب تاني")
	}
	sc := p.Scenes[i]
	if sc.ID == "" {
		sc.ID = ffx.RandID()
	}
	dest := filepath.Join(p.dir, "media_"+sc.ID+ext)
	st.mu.Unlock()

	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxUploadMedia+1))
	f.Close()
	if err == nil && n > maxUploadMedia {
		err = fmt.Errorf("الملف أكبر من %d ميجا: اضغطه أو قصّه الأول وجرب تاني", maxUploadMedia>>20)
	}
	if err == nil && n == 0 {
		err = errors.New("الملف فاضي: اختار ملف فيه محتوى")
	}
	if err == nil && kind == "video" {
		if _, perr := ffx.ProbeDuration(tmp); perr != nil {
			err = errors.New("مش قادر أقرا الفيديو ده: اتأكد إنه ملف سليم (mp4 أو mov) وجرب تاني")
		}
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	st.update(p, func() {
		sc.Media, sc.MediaKind, sc.Source = filepath.Base(dest), kind, ""
		if p.Status == "done" {
			p.Status, p.Output, p.Subtitles = "draft", "", ""
		}
		p.addLog("scene %d: using your own %s", i+1, kind)
	})
	return nil
}

func registerUploadRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/media", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var i int
		if _, err := fmt.Sscanf(r.PathValue("i"), "%d", &i); err != nil {
			http.Error(w, "رقم المشهد غلط: حدّث الصفحة وجرب تاني", 400)
			return
		}
		if err := st.attachMedia(p, i, r.URL.Query().Get("name"), r.Body); err != nil {
			code := 400
			if errors.Is(err, errBusy) {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
}
