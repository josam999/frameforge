package app

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Watch folder: drop a script file (.txt or .md) into a folder and the app
// picks it up, creates a project from it and queues the render. Files move to
// done/ when they are queued and to failed/ when they cannot be read.

const (
	watchInterval  = 15 * time.Second
	watchMaxBytes  = 200 << 10
	watchScriptExt = ".txt,.md,.markdown"
)

var watchMu sync.Mutex

// watchTick scans the watch folder once and returns the titles it queued.
func (st *Store) watchTick() ([]string, error) {
	watchMu.Lock()
	defer watchMu.Unlock()
	s := st.snapshotSettings()
	dir := strings.TrimSpace(s.WatchDir)
	if !s.WatchEnabled || dir == "" {
		return nil, nil
	}
	if _, err := os.Stat(dir); err != nil {
		// folder removed or never created: config recreates it, the ticker does not
		return nil, nil
	}
	done := filepath.Join(dir, "done")
	failed := filepath.Join(dir, "failed")
	for _, d := range []string{done, failed} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var queued []string
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !strings.Contains(watchScriptExt, ext) {
			continue
		}
		full := filepath.Join(dir, e.Name())
		title := strings.TrimSpace(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
		title = strings.NewReplacer("_", " ", "-", " ").Replace(title)
		if title == "" {
			title = "Untitled"
		}
		raw, rerr := os.ReadFile(full)
		if rerr != nil || len(raw) > watchMaxBytes {
			moveWatchFile(full, failed)
			continue
		}
		if !utf8.Valid(raw) { // not a text file: do not turn mojibake into a video
			moveWatchFile(full, failed)
			continue
		}
		script := cleanText(string(raw))
		if script == "" {
			moveWatchFile(full, failed)
			continue
		}
		p, perr := st.newProject(title, script)
		if perr != nil {
			moveWatchFile(full, failed)
			continue
		}
		if style, serr := st.styleFor("", ""); serr == nil && style != nil {
			st.setStyle(p, style, "افتراضي")
		}
		st.update(p, func() { p.addLog("من مجلد المراقبة: %s", e.Name()) })
		if qerr := st.enqueue(p); qerr != nil {
			st.update(p, func() { p.addLog("تعذر إضافة المشروع للطابور: %v", qerr) })
			moveWatchFile(full, failed)
			continue
		}
		moveWatchFile(full, done)
		queued = append(queued, p.ID)
	}
	return queued, nil
}

// moveWatchFile moves a picked-up file into sub, adding a timestamp so a
// second file with the same name never overwrites the first.
func moveWatchFile(from, sub string) {
	base := filepath.Base(from)
	dst := filepath.Join(sub, base)
	if _, err := os.Stat(dst); err == nil {
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		dst = filepath.Join(sub, stem+"-"+time.Now().Format("20060102-150405")+filepath.Ext(base))
	}
	_ = os.Rename(from, dst)
}

func (st *Store) snapshotSettings() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.Settings
}

// startWatcher runs the scan in the background for the life of the process.
func (st *Store) startWatcher() {
	go func() {
		for {
			time.Sleep(watchInterval)
			if _, err := st.watchTick(); err != nil {
				log.Printf("watch folder: %v", err)
			}
		}
	}()
}

type watchView struct {
	Dir     string   `json:"dir"`
	Enabled bool     `json:"enabled"`
	Pending []string `json:"pending"`
	Done    []string `json:"done"`
	Failed  []string `json:"failed"`
}

func watchList(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	if out == nil {
		out = []string{}
	}
	return out
}

func (st *Store) watchView() watchView {
	s := st.snapshotSettings()
	v := watchView{Dir: s.WatchDir, Enabled: s.WatchEnabled,
		Pending: []string{}, Done: []string{}, Failed: []string{}}
	if v.Dir == "" {
		return v
	}
	v.Pending = watchList(v.Dir)
	v.Done = watchList(filepath.Join(v.Dir, "done"))
	v.Failed = watchList(filepath.Join(v.Dir, "failed"))
	return v
}

func registerWatchRoutes(mux *http.ServeMux, st *Store) {
	st.startWatcher()

	mux.HandleFunc("GET /api/watch", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.watchView())
	})
	mux.HandleFunc("POST /api/watch/config", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Dir     string `json:"dir"`
			Enabled bool   `json:"enabled"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		dir := strings.TrimSpace(in.Dir)
		if dir != "" {
			abs, err := filepath.Abs(dir)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if err := os.MkdirAll(abs, 0o755); err != nil {
				http.Error(w, "مش قادر أستخدم المجلد ده: اختار مجلد تاني عندك صلاحية كتابة فيه ("+err.Error()+")", 400)
				return
			}
			dir = abs
		}
		st.mu.Lock()
		st.Settings.WatchDir = dir
		st.Settings.WatchEnabled = in.Enabled && dir != ""
		err := saveSettings(st.dir, st.Settings)
		st.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, st.watchView())
	})
	mux.HandleFunc("POST /api/watch/scan", func(w http.ResponseWriter, r *http.Request) {
		ids, err := st.watchTick()
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		v := st.watchView()
		writeJSON(w, map[string]interface{}{"queued": ids, "watch": v})
	})
}

func init() { extraRoutes = append(extraRoutes, registerWatchRoutes) }
