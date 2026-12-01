package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"frameforge/internal/ffx"
	"os"
	"strings"
)

// Staged, resumable rendering.
//
// Every expensive product of a run (a scene clip, a narration file, the mixed
// video, a branding segment) is written to a temp file, renamed into place and
// stamped with a sidecar "<file>.key". The key is a hash of everything that
// affects the file. A later run recomputes the key and reuses the file when it
// matches, so an interrupted run resumes where it stopped and editing one
// scene re-renders only that scene.

// hashKey hashes its parts into a short stable key.
func hashKey(parts ...interface{}) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%v\x00", p)
	}
	return hex.EncodeToString(h.Sum(nil))[:20]
}

// fileSig identifies a file by size and modification time ("" when missing).
func fileSig(path string) string {
	if path == "" {
		return ""
	}
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d-%d", fi.Size(), fi.ModTime().UnixNano())
}

func keyPath(file string) string { return file + ".key" }

// keyMatches reports whether file exists, is not empty and carries key.
func keyMatches(file, key string) bool {
	fi, err := os.Stat(file)
	if err != nil || fi.Size() == 0 {
		return false
	}
	raw, err := os.ReadFile(keyPath(file))
	return err == nil && strings.TrimSpace(string(raw)) == key
}

func writeKey(file, key string) { ffx.WriteFileAtomic(keyPath(file), []byte(key), 0o644) }

// Progress is per-stage state for the dashboard.
type StageProg struct {
	State  string `json:"state"` // pending active done skipped stopped failed
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Reused int    `json:"reused"` // finished from cache without work
	Pct    int    `json:"pct"`    // 0-100 inside the stage
}

var stageOrder = []string{"planning", "assets", "voice", "clips", "mix", "brand"}

// stageWeight is each stage's share of the overall bar.
var stageWeight = map[string]int{"planning": 5, "assets": 10, "voice": 15, "clips": 25, "mix": 40, "brand": 5}

func (p *Project) stage(name string) *StageProg {
	if p.Progress == nil {
		p.Progress = map[string]*StageProg{}
	}
	sp := p.Progress[name]
	if sp == nil {
		sp = &StageProg{State: "pending"}
		p.Progress[name] = sp
	}
	return sp
}

// resetProgress marks every stage pending (caller holds the lock).
func (p *Project) resetProgress() {
	p.Progress = map[string]*StageProg{}
	for _, n := range stageOrder {
		p.stage(n)
	}
}

func (st *Store) stageBegin(p *Project, name string, total int) {
	st.update(p, func() {
		sp := p.stage(name)
		*sp = StageProg{State: "active", Total: total}
	})
}

// stageStep counts one finished unit; reused says it came from the cache.
func (st *Store) stageStep(p *Project, name string, reused bool) {
	st.update(p, func() {
		sp := p.stage(name)
		sp.Done++
		if reused {
			sp.Reused++
		}
		if sp.Total > 0 {
			sp.Pct = sp.Done * 100 / sp.Total
		}
	})
}

// stagePct sets the percentage inside a stage (in memory, saved with the next update).
func (st *Store) stagePct(p *Project, name string, pct int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if sp := p.stage(name); pct > sp.Pct && pct <= 100 {
		sp.Pct = pct
	}
}

func (st *Store) stageEnd(p *Project, name, state string) {
	st.update(p, func() {
		sp := p.stage(name)
		sp.State = state
		if state == "done" {
			sp.Pct = 100
			if sp.Total > 0 {
				sp.Done = sp.Total
			}
		}
	})
}

// markActive moves every active stage to state (stopped, failed).
func (p *Project) markActive(state string) {
	for _, sp := range p.Progress {
		if sp.State == "active" {
			sp.State = state
		}
	}
}

// percent is the overall progress, weighted by stage cost.
func (p *Project) percent() int {
	tot, got := 0, 0
	for _, n := range stageOrder {
		w := stageWeight[n]
		tot += w
		sp := p.Progress[n]
		if sp == nil {
			continue
		}
		switch sp.State {
		case "done", "skipped":
			got += w
		case "active", "stopped", "failed":
			got += w * sp.Pct / 100
		}
	}
	if tot == 0 {
		return 0
	}
	return got * 100 / tot
}

type stageView struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Reused int    `json:"reused"`
	Pct    int    `json:"pct"`
}

// stageViews lists the stages in pipeline order (caller holds the lock).
func (p *Project) stageViews() []stageView {
	if len(p.Progress) == 0 {
		return nil
	}
	var out []stageView
	for _, n := range stageOrder {
		sp := p.Progress[n]
		if sp == nil {
			sp = &StageProg{State: "pending"}
		}
		out = append(out, stageView{n, sp.State, sp.Done, sp.Total, sp.Reused, sp.Pct})
	}
	return out
}
