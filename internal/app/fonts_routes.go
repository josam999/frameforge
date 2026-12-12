package app

import (
	"net/http"
	"sort"
)

func registerFontRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/fonts", func(w http.ResponseWriter, r *http.Request) {
		fonts := st.listFonts()
		have := map[string]bool{}
		for _, f := range fonts {
			have[f.File] = true
		}
		type rec struct {
			ID        string `json:"id"`
			Label     string `json:"label"`
			Installed bool   `json:"installed"`
		}
		var recs []rec
		for id, rf := range recommendedFonts {
			recs = append(recs, rec{id, rf.Label, have[rf.File]})
		}
		sort.Slice(recs, func(i, j int) bool { return recs[i].ID < recs[j].ID })
		writeJSON(w, map[string]interface{}{"fonts": fonts, "recommended": recs, "styled_captions": assAvailable()})
	})
	mux.HandleFunc("POST /api/fonts", func(w http.ResponseWriter, r *http.Request) {
		name, err := st.saveFont(r.URL.Query().Get("name"), r.Body)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"name": name})
	})
	mux.HandleFunc("POST /api/fonts/install", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		name, err := st.installRecommendedFont(in.ID)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"name": name})
	})
	mux.HandleFunc("DELETE /api/fonts/{name}", func(w http.ResponseWriter, r *http.Request) {
		if err := st.deleteFont(r.PathValue("name")); err != nil {
			http.Error(w, err.Error(), 404)
			return
		}
		writeJSON(w, map[string]string{"status": "deleted"})
	})
}
