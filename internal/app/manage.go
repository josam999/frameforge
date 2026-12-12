package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
)

var errBusy = errors.New("المشروع شغال: الغيه الأول")

// lookup finds a project by id.
func (st *Store) lookup(id string) (*Project, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	p, ok := st.Projects[id]
	return p, ok
}

// cancelRequested reports whether the user asked to stop this run.
func (st *Store) cancelRequested(p *Project) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return p.cancelReq
}

// stopIfCancelled ends the run early when the user cancelled. It returns true
// when the caller should return.
func (st *Store) stopIfCancelled(p *Project) bool {
	if !st.cancelRequested(p) {
		return false
	}
	st.update(p, func() {
		p.cancelReq = false
		p.markActive("stopped")
		p.Status, p.Error = "draft", ""
		p.addLog("cancelled")
	})
	return true
}

// cancel stops a queued project at once, or a running one at the next step.
func (st *Store) cancel(p *Project) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case p.Status == "queued":
		p.Status = "draft"
		p.addLog("removed from queue")
	case isWorking(p.Status):
		p.cancelReq = true
		p.addLog("cancel requested, stopping after the current step")
	default:
		return errors.New("project is not running")
	}
	st.saveProjectLocked(p)
	return nil
}

func (st *Store) deleteProject(p *Project) error {
	st.mu.Lock()
	if isWorking(p.Status) {
		st.mu.Unlock()
		return errBusy
	}
	delete(st.Projects, p.ID)
	dir := p.dir
	st.mu.Unlock()
	return os.RemoveAll(dir)
}

// editScenes runs fn on the project's scene list while the project is idle.
func (st *Store) editScenes(p *Project, fn func(sc []*Scene) ([]*Scene, error)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if isWorking(p.Status) {
		return errBusy
	}
	out, err := fn(p.Scenes)
	if err != nil {
		return err
	}
	p.Scenes = out
	if p.Status == "done" {
		p.Status = "draft" // the old video no longer matches the scenes
		p.Output, p.Subtitles = "", ""
	}
	st.saveProjectLocked(p)
	return nil
}

func decode(r *http.Request, v interface{}) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}

func registerManageRoutes(mux *http.ServeMux, st *Store) {
	project := func(w http.ResponseWriter, r *http.Request) (*Project, bool) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
		}
		return p, ok
	}
	fail := func(w http.ResponseWriter, err error) {
		code := 400
		if errors.Is(err, errBusy) {
			code = 409
		}
		http.Error(w, err.Error(), code)
	}
	ok := func(w http.ResponseWriter) { writeJSON(w, map[string]string{"status": "ok"}) }

	mux.HandleFunc("DELETE /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		if p, found := project(w, r); found {
			if err := st.deleteProject(p); err != nil {
				fail(w, err)
				return
			}
			ok(w)
		}
	})
	mux.HandleFunc("POST /api/projects/{id}/rename", func(w http.ResponseWriter, r *http.Request) {
		p, found := project(w, r)
		if !found {
			return
		}
		var in struct {
			Title string `json:"title"`
		}
		if decode(r, &in) != nil || strings.TrimSpace(in.Title) == "" {
			http.Error(w, "اكتب اسم المشروع", 400)
			return
		}
		st.update(p, func() { p.Title = strings.TrimSpace(in.Title) })
		ok(w)
	})
	mux.HandleFunc("POST /api/projects/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if p, found := project(w, r); found {
			if err := st.cancel(p); err != nil {
				fail(w, err)
				return
			}
			ok(w)
		}
	})

	sceneIdx := func(w http.ResponseWriter, r *http.Request, p *Project) (int, bool) {
		i, err := strconv.Atoi(r.PathValue("i"))
		st.mu.Lock()
		n := len(p.Scenes)
		st.mu.Unlock()
		if err != nil || i < 0 || i >= n {
			http.Error(w, "المشهد مش موجود: حدّث الصفحة (F5) وجرب تاني", 404)
			return 0, false
		}
		return i, true
	}

	mux.HandleFunc("POST /api/projects/{id}/scenes", func(w http.ResponseWriter, r *http.Request) {
		p, found := project(w, r)
		if !found {
			return
		}
		var in struct {
			Text     string `json:"text"`
			Keywords string `json:"keywords"`
			After    int    `json:"after"` // insert after this index, -1 = at the start
		}
		if decode(r, &in) != nil || strings.TrimSpace(in.Text) == "" {
			http.Error(w, "اكتب نص المشهد", 400)
			return
		}
		kw := strings.TrimSpace(in.Keywords)
		if kw == "" {
			kw = keywordsOf(in.Text)
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) {
			at := in.After + 1
			if at < 0 || at > len(sc) {
				at = len(sc)
			}
			ns := &Scene{Text: strings.TrimSpace(in.Text), Keywords: kw}
			out := append([]*Scene{}, sc[:at]...)
			out = append(out, ns)
			return append(out, sc[at:]...), nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/text", func(w http.ResponseWriter, r *http.Request) {
		p, found := project(w, r)
		if !found {
			return
		}
		i, valid := sceneIdx(w, r, p)
		if !valid {
			return
		}
		var in struct {
			Text string `json:"text"`
		}
		if decode(r, &in) != nil || strings.TrimSpace(in.Text) == "" {
			http.Error(w, "اكتب نص المشهد", 400)
			return
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) {
			sc[i].Text = strings.TrimSpace(in.Text)
			sc[i].Duration = 0
			return sc, nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/move", func(w http.ResponseWriter, r *http.Request) {
		p, found := project(w, r)
		if !found {
			return
		}
		i, valid := sceneIdx(w, r, p)
		if !valid {
			return
		}
		var in struct {
			Dir int `json:"dir"`
		}
		if decode(r, &in) != nil || (in.Dir != -1 && in.Dir != 1) {
			http.Error(w, "dir must be -1 or 1", 400)
			return
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) {
			j := i + in.Dir
			if j < 0 || j >= len(sc) {
				return nil, errors.New("مش ممكن يتحرك أكتر من كده")
			}
			sc[i], sc[j] = sc[j], sc[i]
			return sc, nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
	mux.HandleFunc("DELETE /api/projects/{id}/scenes/{i}", func(w http.ResponseWriter, r *http.Request) {
		p, found := project(w, r)
		if !found {
			return
		}
		i, valid := sceneIdx(w, r, p)
		if !valid {
			return
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) {
			if len(sc) <= 1 {
				return nil, errors.New("المشروع لازم يبقى فيه مشهد واحد على الأقل")
			}
			return append(sc[:i:i], sc[i+1:]...), nil
		})
		if err != nil {
			fail(w, err)
			return
		}
		ok(w)
	})
}
