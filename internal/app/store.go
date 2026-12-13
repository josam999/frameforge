package app

import (
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Scene is one beat of the video: its line of script, the stock-footage
// search keywords, and the media the pipeline found or made for it.
type Scene struct {
	ID          string   `json:"id,omitempty"` // stable id, names the media file
	Text        string   `json:"text"`
	Keywords    string   `json:"keywords"`
	Media       string   `json:"media"` // file name inside the project dir
	MediaKind   string   `json:"media_kind"`
	Source      string   `json:"source,omitempty"` // stock link the media came from, used to avoid repeats
	Duration    float64  `json:"duration"`
	Length      float64  `json:"length,omitempty"`       // min seconds on screen, 0 = auto
	VoiceID     string   `json:"voice_id,omitempty"`     // per-scene ElevenLabs voice, empty = default
	Mood        string   `json:"mood,omitempty"`         // calm upbeat dramatic sad mysterious, empty = guessed
	Role        string   `json:"role,omitempty"`         // smart director: hook, problem, explanation, ...
	Pacing      string   `json:"pacing,omitempty"`       // smart director: calm | steady | fast | punchy
	Energy      float64  `json:"energy,omitempty"`       // smart director: 0-1 editorial energy
	CaptionMode string   `json:"caption_mode,omitempty"` // smart director: punch | pop | clean | minimal | off
	Transition  string   `json:"transition,omitempty"`   // smart director: xfade for the boundary after this scene
	Emphasis    []string `json:"emphasis,omitempty"`     // smart director: exact phrases to highlight
	Extra       []string `json:"extra,omitempty"`        // extra stock shots for a long scene (file names in the project dir)
	ExtraSrc    []string `json:"extra_src,omitempty"`    // where the extra shots came from, to avoid repeats

	narration string // narration file name, set during the voice stage
	words     string // word-timings sidecar (free voice), for word-by-word captions
}

// Project is one video job with its pipeline state.
type Project struct {
	ID        string                `json:"id"`
	Title     string                `json:"title"`
	Script    string                `json:"script"`
	CreatedAt time.Time             `json:"created_at"`
	Status    string                `json:"status"` // draft planning assets voice rendering done failed
	Error     string                `json:"error,omitempty"`
	Log       []string              `json:"log"`
	Scenes    []*Scene              `json:"scenes"`
	Output    string                `json:"output,omitempty"`
	Subtitles string                `json:"subtitles,omitempty"`
	Style     *Style                `json:"style,omitempty"` // template/preset on top of global settings; nil = global
	StyleName string                `json:"style_name,omitempty"`
	Captions  *CaptionCfg           `json:"captions,omitempty"`   // per-project caption override; nil = use the global caption settings
	BrandOff  bool                  `json:"brand_off,omitempty"`  // skip logo/intro/outro for this video
	MoodMusic bool                  `json:"mood_music,omitempty"` // switch music track by scene mood
	Lang      string                `json:"lang,omitempty"`       // output language code, empty = as written
	Usage     *Usage                `json:"usage,omitempty"`      // per-video service usage for the report
	Progress  map[string]*StageProg `json:"progress,omitempty"`   // per-stage progress of the last run
	Meta      *Meta                 `json:"meta,omitempty"`       // title, description, hashtags and thumbnail
	Variant   bool                  `json:"variant,omitempty"`    // a 16:9 or 1:1 copy: never makes further copies
	Warning   string                `json:"warning,omitempty"`    // finished, but something needs a look (e.g. silent scenes)

	voiceFailed int // scenes of the current run that fell back to silence

	dir string

	cancelReq bool // set by the cancel endpoint, checked between pipeline steps
}

func isWorking(status string) bool {
	switch status {
	case "queued", "planning", "assets", "voice", "rendering":
		return true
	}
	return false
}

func (p *Project) addLog(format string, a ...interface{}) {
	p.Log = append(p.Log, time.Now().Format("15:04:05")+" "+fmt.Sprintf(format, a...))
	if len(p.Log) > 300 {
		p.Log = p.Log[len(p.Log)-300:]
	}
}

// Store owns settings, projects and their persistence under the data dir.
type Store struct {
	dir      string
	mu       sync.Mutex
	Settings Settings
	Projects map[string]*Project
	queue    chan *Project
	bulk     bulkState
	hw       hwState // hardware-encoder test result
	tr       *translator
}

func OpenStore(dir string) (*Store, error) { return openStore(dir, true) }

// openStore opens a data dir. With startWorker false the queue exists but
// nothing consumes it, which is what tests want: a queued render would keep
// writing files into the test's temp dir after the test finished.
func openStore(dir string, startWorker bool) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o755); err != nil {
		return nil, err
	}
	os.MkdirAll(filepath.Join(dir, "cache"), 0o755)
	st := &Store{dir: dir, Settings: loadSettings(dir), Projects: map[string]*Project{}}
	st.tr = newTranslator(filepath.Join(dir, "cache"))
	entries, _ := os.ReadDir(filepath.Join(dir, "projects"))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "projects", e.Name(), "project.json"))
		if err != nil {
			continue
		}
		var p Project
		if json.Unmarshal(b, &p) != nil {
			continue
		}
		p.dir = filepath.Join(dir, "projects", e.Name())
		if isWorking(p.Status) { // interrupted run
			p.Status = "draft"
			p.markActive("stopped") // finished scene clips and narration stay cached; Run resumes
			p.addLog("التنفيذ اللي فات اتقطع: المشروع رجع مسودة")
			// write it back, or the next start reports the same interruption again
			if b, err := json.MarshalIndent(&p, "", "  "); err == nil {
				ffx.WriteFileAtomic(filepath.Join(p.dir, "project.json"), b, 0o644)
			}
		}
		st.Projects[p.ID] = &p
	}
	st.sweepTemps()
	st.queue = make(chan *Project, queueSize)
	if startWorker {
		st.startQueue()
	}
	return st, nil
}

// isTempFile reports whether a name is a half-written file a killed run leaves
// behind. Every stage writes to a temp name and renames it into place, so these
// are the only names a crash can strand:
//   - a clip, the mixed video or a brand segment still encoding: *.tmp.mp4
//   - a thumbnail or a music copy: *.tmp.jpg, *.tmp.mp3
//   - a voice part from the free service: narr_001.part2.mp3
//   - a download or a font mid-copy: *.part
//   - one of the .tmp-* files an atomic write creates before its rename
func isTempFile(name string) bool {
	switch {
	case strings.HasPrefix(name, ".tmp-"):
		return true
	case strings.Contains(name, ".tmp."), strings.HasSuffix(name, ".tmp"), strings.HasSuffix(name, ".part"):
		return true
	}
	if i := strings.LastIndex(name, ".part"); i > 0 {
		rest := name[i+len(".part"):]
		if dot := strings.IndexByte(rest, '.'); dot > 0 {
			digits := rest[:dot]
			for _, r := range digits {
				if r < '0' || r > '9' {
					return false
				}
			}
			return true // narr_001.part2.mp3
		}
	}
	return false
}

// sweepDir deletes the temp files a killed run left in one folder and returns
// how many bytes that freed. Everything else in a project folder is a finished,
// keyed stage file and stays.
func sweepDir(dir string) int64 {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	var freed int64
	for _, e := range entries {
		if e.IsDir() || !isTempFile(e.Name()) {
			continue
		}
		if fi, err := e.Info(); err == nil {
			freed += fi.Size()
		}
		os.Remove(filepath.Join(dir, e.Name()))
	}
	return freed
}

// sweepProject cleans one project folder. It runs when that project's run ends,
// including a cancelled one, so a stopped render leaves nothing behind even when
// the process itself is killed before the next start.
func (st *Store) sweepProject(p *Project) {
	if p == nil || p.dir == "" {
		return
	}
	if freed := sweepDir(p.dir); freed > 0 {
		st.update(p, func() {
			p.addLog("اتنضف %.1f ميجا ملفات مؤقتة من التشغيل اللي فات", float64(freed)/(1<<20))
		})
	}
}

// sweepTemps deletes the temp files a killed run leaves behind: a half-written
// clip or upload can be hundreds of megabytes, which on a phone is real disk.
// It runs once at startup, over every project and the shared cache, because a
// SIGKILL leaves no chance to clean up in place.
func (st *Store) sweepTemps() {
	projects, err := os.ReadDir(filepath.Join(st.dir, "projects"))
	if err == nil {
		for _, p := range projects {
			if p.IsDir() {
				sweepDir(filepath.Join(st.dir, "projects", p.Name()))
			}
		}
	}
	sweepDir(filepath.Join(st.dir, "cache"))
	sweepDir(st.brandDir())
	sweepDir(st.musicDir())
}

func (st *Store) saveProjectLocked(p *Project) {
	b, _ := json.MarshalIndent(p, "", "  ")
	ffx.WriteFileAtomic(filepath.Join(p.dir, "project.json"), b, 0o644)
}

// update mutates a project under the lock and persists it.
func (st *Store) update(p *Project, fn func()) {
	st.mu.Lock()
	defer st.mu.Unlock()
	fn()
	st.saveProjectLocked(p)
}

// cleanText drops control characters (a NUL from a file that is not UTF-8
// would otherwise reach the narration text, the subtitle file and the ffmpeg
// filter graph) and trims the result.
func cleanText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\n' || r == '\t' || r == '\r' || !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func (st *Store) newProject(title, script string) (*Project, error) {
	p := &Project{
		ID:        ffx.RandID(),
		Title:     cleanText(title),
		Script:    cleanText(script),
		CreatedAt: time.Now(),
		Status:    "draft",
		dir:       filepath.Join(st.dir, "projects", ffx.RandID()),
	}
	// keep dir name == id for tidy URLs
	p.dir = filepath.Join(st.dir, "projects", p.ID)
	if err := os.MkdirAll(p.dir, 0o755); err != nil {
		return nil, err
	}
	st.mu.Lock()
	st.Projects[p.ID] = p
	st.saveProjectLocked(p)
	st.mu.Unlock()
	return p, nil
}
