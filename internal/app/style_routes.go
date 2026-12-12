package app

import (
	"net/http"
	"strings"
)

func registerStyleRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/templates", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, builtinTemplates())
	})
	mux.HandleFunc("GET /api/presets", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.presetNames())
	})
	// save the current global style (or the given project's style) as a preset
	mux.HandleFunc("POST /api/presets", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name      string `json:"name"`
			ProjectID string `json:"project_id"`
		}
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		var s Style
		if p, ok := st.lookup(in.ProjectID); ok && in.ProjectID != "" {
			s = styleOf(st.effective(p))
		} else {
			st.mu.Lock()
			s = styleOf(st.Settings)
			st.mu.Unlock()
		}
		if err := st.savePreset(in.Name, s); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, st.presetNames())
	})
	mux.HandleFunc("DELETE /api/presets/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := st.deletePreset(r.PathValue("name")); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		writeJSON(w, st.presetNames())
	})
	// apply a template or preset to a project ("" and "" clears it)
	mux.HandleFunc("POST /api/projects/{id}/style", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var in struct {
			Template string `json:"template"`
			Preset   string `json:"preset"`
		}
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		s, err := st.styleFor(strings.TrimSpace(in.Template), strings.TrimSpace(in.Preset))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		name := strings.TrimSpace(in.Preset)
		if t, ok := templateByID(strings.TrimSpace(in.Template)); ok {
			name = t.Label
		}
		if err := st.setStyle(p, s, name); err != nil {
			code := 400
			if err == errBusy {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
}
