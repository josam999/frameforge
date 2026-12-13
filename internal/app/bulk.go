package app

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	maxBulkTopics = 30
	bulkGap       = 5 * time.Second // spacing between Gemini calls, the free quota is per minute
)

type bulkState struct {
	mu      sync.Mutex
	Running bool     `json:"running"`
	Total   int      `json:"total"`
	Done    int      `json:"done"`
	Queued  []string `json:"queued"`
	Failed  []string `json:"failed"`
	stop    bool
}

// startBulk writes a script for each topic (one at a time, paced) and queues the videos.
func (st *Store) startBulk(topics []string, lang string, gap time.Duration) bool {
	b := &st.bulk
	b.mu.Lock()
	if b.Running {
		b.mu.Unlock()
		return false
	}
	b.Running, b.Total, b.Done, b.stop = true, len(topics), 0, false
	b.Queued, b.Failed = []string{}, []string{}
	b.mu.Unlock()
	go func() {
		for i, t := range topics {
			b.mu.Lock()
			stop := b.stop
			b.mu.Unlock()
			if stop {
				break
			}
			if i > 0 {
				time.Sleep(gap)
			}
			text, _, _, err := st.generateScriptWarn(scriptRequest{Idea: t, Language: lang})
			var id string
			if err == nil {
				var ids []string
				ids, err = st.enqueueBatch([]batchItem{{Title: t, Script: text}})
				if len(ids) > 0 {
					id = ids[0]
				}
			}
			b.mu.Lock()
			b.Done++
			if err != nil || id == "" {
				b.Failed = append(b.Failed, t)
			} else {
				b.Queued = append(b.Queued, id)
			}
			b.mu.Unlock()
		}
		b.mu.Lock()
		b.Running = false
		b.mu.Unlock()
	}()
	return true
}

func registerBulkRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/bulk/topics", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		on := st.Settings.BulkTopics
		st.mu.Unlock()
		if !on {
			http.Error(w, "خيار قايمة الأفكار مقفول: شغّله من الإعدادات الأول", 403)
			return
		}
		var in struct {
			Topics   []string `json:"topics"`
			Language string   `json:"language"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		var topics []string
		for _, t := range in.Topics {
			t = strings.Join(strings.Fields(t), " ")
			if r := []rune(t); len(r) > 300 {
				t = string(r[:300])
			}
			if t != "" && len(topics) < maxBulkTopics {
				topics = append(topics, t)
			}
		}
		lang := in.Language
		if lang != "ar" && lang != "en" {
			lang = ""
		}
		if len(topics) == 0 {
			http.Error(w, "اكتب فكرة واحدة على الأقل", 400)
			return
		}
		if !st.startBulk(topics, lang, bulkGap) {
			http.Error(w, "فيه دفعة أفكار شغالة بالفعل: استنى تخلص أو دوس وقّف", 409)
			return
		}
		writeJSON(w, map[string]interface{}{"started": len(topics)})
	})
	mux.HandleFunc("GET /api/bulk/status", func(w http.ResponseWriter, r *http.Request) {
		b := &st.bulk
		b.mu.Lock()
		defer b.mu.Unlock()
		writeJSON(w, map[string]interface{}{"running": b.Running, "total": b.Total, "done": b.Done, "queued": b.Queued, "failed": b.Failed})
	})
	mux.HandleFunc("POST /api/bulk/stop", func(w http.ResponseWriter, r *http.Request) {
		st.bulk.mu.Lock()
		st.bulk.stop = true
		st.bulk.mu.Unlock()
		writeJSON(w, map[string]bool{"ok": true})
	})
}
