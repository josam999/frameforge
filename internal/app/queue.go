package app

import (
	"errors"
	"fmt"
	"strings"
)

const queueSize = 1000

// maxBatchItems caps one batch so a huge paste cannot fill the queue or the
// disk in one request.
const maxBatchItems = 200

// startQueue runs queued projects one at a time, in the order they were added.
// The channel itself is made in openStore, so a store without a worker still
// accepts work (and reports a full queue instead of blocking on a nil channel).
func (st *Store) startQueue() {
	go func() {
		for p := range st.queue {
			st.mu.Lock()
			still := p.Status == "queued"
			st.mu.Unlock()
			if still {
				st.runPipeline(p)
			}
		}
	}()
}

// enqueue marks a project queued and hands it to the worker.
func (st *Store) enqueue(p *Project) error {
	st.mu.Lock()
	if isWorking(p.Status) {
		st.mu.Unlock()
		return errors.New("المشروع شغال أو في الطابور بالفعل: استنى يخلص أو الغيه")
	}
	p.Status, p.Error = "queued", ""
	p.addLog("added to queue")
	st.saveProjectLocked(p)
	st.mu.Unlock()
	select {
	case st.queue <- p:
		return nil
	default:
		st.update(p, func() { p.Status, p.Error = "draft", "الطابور مليان: استنى شوية وجرب تاني" })
		return errors.New("الطابور مليان: استنى شوية وجرب تاني")
	}
}

type batchItem struct {
	Title  string `json:"title"`
	Script string `json:"script"`
}

// enqueueBatch creates one project per non-empty script and queues them all.
func (st *Store) enqueueBatch(items []batchItem) ([]string, error) {
	if len(items) > maxBatchItems {
		return nil, fmt.Errorf("too many scripts in one batch: %d, the limit is %d", len(items), maxBatchItems)
	}
	if room := queueSize - len(st.queue); len(items) > room {
		return nil, fmt.Errorf("the queue has room for %d more projects, this batch has %d: split it or wait", room, len(items))
	}
	var ids []string
	for i, it := range items {
		script := strings.TrimSpace(it.Script)
		if script == "" {
			continue
		}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			r := []rune(script)
			if len(r) > 40 {
				r = r[:40]
			}
			title = strings.Join(strings.Fields(string(r)), " ")
		}
		_ = i
		p, err := st.newProject(title, script)
		if err != nil {
			return ids, err
		}
		if err := st.enqueue(p); err != nil {
			return ids, err
		}
		ids = append(ids, p.ID)
	}
	return ids, nil
}
