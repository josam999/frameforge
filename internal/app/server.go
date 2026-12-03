package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"frameforge/web"
)

type projectSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	Scenes    int    `json:"scenes"`
	Thumb     string `json:"thumb,omitempty"`
	ThumbKind string `json:"thumb_kind,omitempty"`
}

type sceneView struct {
	Text      string  `json:"text"`
	Keywords  string  `json:"keywords"`
	MediaURL  string  `json:"media_url,omitempty"`
	MediaKind string  `json:"media_kind,omitempty"`
	Duration  float64 `json:"duration"`
	VoiceID   string  `json:"voice_id,omitempty"`
	Length    float64 `json:"length,omitempty"`
	// smart director plan, empty when the switch is off
	Role        string   `json:"role,omitempty"`
	Pacing      string   `json:"pacing,omitempty"`
	CaptionMode string   `json:"caption_mode,omitempty"`
	Transition  string   `json:"transition,omitempty"`
	Energy      float64  `json:"energy,omitempty"`
	Emphasis    []string `json:"emphasis,omitempty"`
}

type projectView struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Status    string      `json:"status"`
	Error     string      `json:"error,omitempty"`
	Log       []string    `json:"log,omitempty"`
	Scenes    []sceneView `json:"scenes"`
	OutputURL string      `json:"output_url,omitempty"`
	StyleName string      `json:"style_name,omitempty"`
	SRTURL    string      `json:"srt_url,omitempty"`
	BrandOff  bool        `json:"brand_off,omitempty"`
	Stages    []stageView `json:"stages,omitempty"` // per-stage progress of the last run
	Percent   int         `json:"percent"`          // overall progress 0-100
}

func NewServer(st *Store) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(web.Dashboard)
	})
	mux.HandleFunc("GET /static/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(web.AppJS)
	})
	mux.HandleFunc("GET /static/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		w.Write(web.StyleCSS)
	})
	mux.HandleFunc("GET /logo.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(web.Logo)
	})

	registerManageRoutes(mux, st)
	registerStyleRoutes(mux, st)
	registerFontRoutes(mux, st)
	registerUploadRoutes(mux, st)
	registerScriptRoutes(mux, st)
	registerTrendsRoutes(mux, st)
	registerPreviewRoutes(mux, st)
	registerPublishRoutes(mux, st)
	registerExtraRoutes(mux, st)
	registerMetaRoutes(mux, st)
	registerBulkRoutes(mux, st)

	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		defer st.mu.Unlock()
		writeJSON(w, st.Settings.masked())
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var s Settings
		if err := decode(r, &s); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		st.mu.Lock()
		s.mergeSecrets(st.Settings)
		if s.WatchDir == "" { // the watch folder has its own endpoint; keep it unless that page changed it
			s.WatchDir, s.WatchEnabled = st.Settings.WatchDir, st.Settings.WatchEnabled
		}
		s.normalize()
		st.Settings = s
		err := saveSettings(st.dir, s)
		st.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, s.masked())
	})

	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		var out []projectSummary
		for _, p := range st.Projects {
			s := projectSummary{ID: p.ID, Title: p.Title, Status: p.Status, Scenes: len(p.Scenes)}
			for _, sc := range p.Scenes {
				if sc.Media != "" {
					s.Thumb = "/files/" + p.ID + "/" + sc.Media
					s.ThumbKind = sc.MediaKind
					break
				}
			}
			out = append(out, s)
		}
		st.mu.Unlock()
		if out == nil {
			out = []projectSummary{}
		}
		writeJSON(w, out)
	})

	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Title    string `json:"title"`
			Script   string `json:"script"`
			Template string `json:"template"`
			Preset   string `json:"preset"`
		}
		if err := decode(r, &in); err != nil || in.Script == "" {
			http.Error(w, "title and script required", 400)
			return
		}
		style, err := st.styleFor(in.Template, in.Preset)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		p, err := st.newProject(in.Title, in.Script)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if style != nil {
			name := in.Preset
			if t, ok := templateByID(in.Template); ok {
				name = t.Label
			}
			st.setStyle(p, style, name)
		}
		writeJSON(w, map[string]string{"id": p.ID})
	})

	mux.HandleFunc("GET /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		if !ok {
			st.mu.Unlock()
			http.Error(w, "not found", 404)
			return
		}
		v := projectView{ID: p.ID, Title: p.Title, Status: p.Status, Error: p.Error, Log: p.Log, StyleName: p.StyleName, BrandOff: p.BrandOff, Stages: p.stageViews(), Percent: p.percent()}
		for _, sc := range p.Scenes {
			sv := sceneView{Text: sc.Text, Keywords: sc.Keywords, Duration: sc.Duration, MediaKind: sc.MediaKind, VoiceID: sc.VoiceID, Length: sc.Length,
				Role: sc.Role, Pacing: sc.Pacing, CaptionMode: sc.CaptionMode, Transition: sc.Transition, Energy: sc.Energy, Emphasis: sc.Emphasis}
			if sc.Media != "" {
				sv.MediaURL = "/files/" + p.ID + "/" + sc.Media
			}
			v.Scenes = append(v.Scenes, sv)
		}
		if p.Output != "" {
			v.OutputURL = "/files/" + p.ID + "/" + p.Output
		}
		if p.Subtitles != "" {
			v.SRTURL = "/files/" + p.ID + "/" + p.Subtitles
		}
		st.mu.Unlock()
		writeJSON(w, v)
	})

	mux.HandleFunc("POST /api/projects/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		if !ok {
			st.mu.Unlock()
			http.Error(w, "not found", 404)
			return
		}
		st.mu.Unlock()
		if err := st.enqueue(p); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		writeJSON(w, map[string]string{"status": "queued"})
	})

	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/keywords", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		i, err := strconv.Atoi(r.PathValue("i"))
		if !ok || err != nil || i < 0 || i >= len(p.Scenes) {
			st.mu.Unlock()
			http.Error(w, "not found", 404)
			return
		}
		st.mu.Unlock()
		var in struct {
			Keywords string `json:"keywords"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		sc := p.Scenes[i]
		st.update(p, func() {
			sc.Keywords = in.Keywords
			sc.Media = ""
			sc.MediaKind = ""
			p.addLog("scene %d: new keywords %q", i+1, in.Keywords)
		})
		go st.fetchSceneAsset(p, sc) // re-fetch just this scene
		writeJSON(w, map[string]string{"status": "refetching"})
	})

	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/voice", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		i, err := strconv.Atoi(r.PathValue("i"))
		if !ok || err != nil || i < 0 || i >= len(p.Scenes) {
			st.mu.Unlock()
			http.Error(w, "not found", 404)
			return
		}
		st.mu.Unlock()
		var in struct {
			VoiceID string `json:"voice_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		st.update(p, func() {
			p.Scenes[i].VoiceID = strings.TrimSpace(in.VoiceID)
			p.addLog("scene %d: voice set to %q (applies on next run)", i+1, p.Scenes[i].VoiceID)
		})
		writeJSON(w, map[string]string{"status": "saved"})
	})

	mux.HandleFunc("POST /api/projects/{id}/scenes/{i}/length", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		i, err := strconv.Atoi(r.PathValue("i"))
		if !ok || err != nil || i < 0 || i >= len(p.Scenes) {
			st.mu.Unlock()
			http.Error(w, "not found", 404)
			return
		}
		st.mu.Unlock()
		var in struct {
			Seconds float64 `json:"seconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Seconds < 0 || in.Seconds > 120 {
			http.Error(w, "seconds must be between 0 and 120", 400)
			return
		}
		st.update(p, func() {
			p.Scenes[i].Length = in.Seconds
			p.addLog("scene %d: length set to %.1fs (0 = auto, applies on next run)", i+1, in.Seconds)
		})
		writeJSON(w, map[string]string{"status": "saved"})
	})

	mux.HandleFunc("GET /api/music", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.listMusic())
	})
	mux.HandleFunc("POST /api/music", func(w http.ResponseWriter, r *http.Request) {
		name, err := st.saveMusic(r.URL.Query().Get("name"), r.Body)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"name": name})
	})
	mux.HandleFunc("DELETE /api/music/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := st.deleteMusic(r.PathValue("name")); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		writeJSON(w, map[string]string{"status": "deleted"})
	})

	mux.HandleFunc("POST /api/projects/{id}/queue", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		st.mu.Unlock()
		if !ok {
			http.Error(w, "not found", 404)
			return
		}
		if err := st.enqueue(p); err != nil {
			http.Error(w, err.Error(), 409)
			return
		}
		writeJSON(w, map[string]string{"status": "queued"})
	})

	mux.HandleFunc("POST /api/batch", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Items []batchItem `json:"items"`
		}
		if err := decode(r, &in); err != nil || len(in.Items) == 0 {
			http.Error(w, "items required", 400)
			return
		}
		if len(in.Items) > maxBatchItems {
			http.Error(w, fmt.Sprintf("too many scripts in one batch: %d, the limit is %d", len(in.Items), maxBatchItems), 400)
			return
		}
		ids, err := st.enqueueBatch(in.Items)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, map[string]interface{}{"queued": ids})
	})

	mux.HandleFunc("GET /files/{id}/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.PathValue("name")) // no traversal
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		st.mu.Unlock()
		if !ok {
			http.Error(w, "not found", 404)
			return
		}
		http.ServeFile(w, r, filepath.Join(p.dir, name))
	})

	return secure(mux)
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
