package main

import (
	"embed"
	"net/http"
	"sort"
	"strings"
)

// Extra features register their routes here from an init function, and ship
// their dashboard code as ui_<name>.js. All ui_*.js files are served together
// as /static/ui.js after app.js, each wrapped so names cannot clash.

var extraRoutes []func(mux *http.ServeMux, st *Store)

//go:embed ui_*.js
var uiFiles embed.FS

func uiBundle() []byte {
	entries, _ := uiFiles.ReadDir(".")
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	var sb strings.Builder
	for _, n := range names {
		b, err := uiFiles.ReadFile(n)
		if err != nil {
			continue
		}
		sb.WriteString("/* " + n + " */\n(function(){\ntry {\n")
		sb.Write(b)
		sb.WriteString("\n} catch (e) { console.error(" + `"` + n + `"` + ", e); }\n})();\n")
	}
	return []byte(sb.String())
}

func registerExtraRoutes(mux *http.ServeMux, st *Store) {
	bundle := uiBundle()
	mux.HandleFunc("GET /static/ui.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(bundle)
	})
	for _, f := range extraRoutes {
		f(mux, st)
	}
}
