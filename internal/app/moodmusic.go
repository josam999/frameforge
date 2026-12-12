package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Music that follows the scene mood. Each library track can be tagged with a
// mood. Every scene gets a mood (guessed from its text, editable). When the
// project has mood music on, the render builds one music bed that switches
// track where the mood changes, with a crossfade, and the normal mixing
// (volume, ducking, fade-out) runs on that bed.

var moods = []string{"calm", "upbeat", "dramatic", "sad", "mysterious"}

func validMood(m string) bool {
	for _, x := range moods {
		if x == m {
			return true
		}
	}
	return false
}

var moodWords = map[string][]string{
	"upbeat":     {"amazing", "fun", "happy", "win", "best", "great", "party", "love", "success", "new", "سعيد", "رائع", "جميل", "نجاح", "فرحة", "احتفال", "حب"},
	"dramatic":   {"war", "fight", "danger", "storm", "never", "must", "shock", "fire", "battle", "حرب", "خطر", "معركة", "عاصفة", "صدمة", "لازم", "نار"},
	"sad":        {"sad", "lost", "death", "alone", "cry", "pain", "miss", "حزين", "موت", "وحيد", "بكاء", "ألم", "فراق", "ضاع"},
	"mysterious": {"secret", "mystery", "dark", "night", "hidden", "unknown", "ancient", "سر", "غموض", "ليل", "مجهول", "مخفي", "قديم", "ظلام"},
}

// moodOf guesses a mood from the scene text; calm when nothing matches.
func moodOf(text string) string {
	t := strings.ToLower(text)
	best, bestN := "calm", 0
	for _, m := range moods {
		n := 0
		for _, w := range moodWords[m] {
			if strings.Contains(t, w) {
				n++
			}
		}
		if n > bestN {
			best, bestN = m, n
		}
	}
	return best
}

func (st *Store) moodsPath() string { return filepath.Join(st.musicDir(), "moods.json") }

func (st *Store) loadTrackMoods() map[string]string {
	out := map[string]string{}
	if b, err := os.ReadFile(st.moodsPath()); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

func (st *Store) setTrackMood(track, mood string) error {
	track, err := cleanMusicName(track)
	if err != nil {
		return err
	}
	if mood != "" && !validMood(mood) {
		return errors.New("unknown mood")
	}
	m := st.loadTrackMoods()
	if mood == "" {
		delete(m, track)
	} else {
		m[track] = mood
	}
	if err := os.MkdirAll(st.musicDir(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return ffx.WriteFileAtomic(st.moodsPath(), b, 0o644)
}

// moodTracks maps each mood to an existing library file.
func (st *Store) moodTracks() map[string]string {
	out := map[string]string{}
	for track, mood := range st.loadTrackMoods() {
		p := filepath.Join(st.musicDir(), track)
		if _, err := os.Stat(p); err == nil {
			if _, dup := out[mood]; !dup || track < filepath.Base(out[mood]) {
				out[mood] = p
			}
		}
	}
	return out
}

type moodSeg struct {
	track string
	dur   float64
}

const moodFade = 1.0

// planMoodSegments groups consecutive scenes that share a track. Segment
// lengths run from one change point to the next; all but the last get the
// crossfade length added because acrossfade overlaps neighbours.
func planMoodSegments(sceneMoods []string, starts, durs []float64, total float64, tracks map[string]string, fallback string) []moodSeg {
	var segs []moodSeg
	var cutAt []float64
	for i, m := range sceneMoods {
		tr := tracks[m]
		if tr == "" {
			tr = fallback
		}
		if tr == "" {
			for _, any := range tracks { // last resort: any tagged track
				tr = any
				break
			}
		}
		if tr == "" {
			return nil
		}
		if len(segs) == 0 || segs[len(segs)-1].track != tr {
			segs = append(segs, moodSeg{track: tr})
			cutAt = append(cutAt, starts[i])
		}
	}
	for i := range segs {
		end := total
		if i+1 < len(segs) {
			end = cutAt[i+1]
		}
		segs[i].dur = end - cutAt[i]
		if i+1 < len(segs) {
			segs[i].dur += moodFade
		}
		if segs[i].dur < moodFade*2 {
			segs[i].dur = moodFade * 2
		}
	}
	return segs
}

// buildMoodBed renders the mood-switching bed and returns its path. It
// returns "" when the project does not use it or fewer than two tracks are
// involved (the normal single track then applies).
func (st *Store) buildMoodBed(p *Project, s Settings, starts, durs []float64, total float64) string {
	st.mu.Lock()
	on := p.MoodMusic
	sm := make([]string, len(p.Scenes))
	for i, sc := range p.Scenes {
		sm[i] = sc.Mood
		if sm[i] == "" {
			sm[i] = moodOf(sc.Text)
		}
	}
	st.mu.Unlock()
	if !on {
		return ""
	}
	segs := planMoodSegments(sm, starts, durs, total, st.moodTracks(), st.musicFile(s))
	if len(segs) < 2 {
		if len(segs) == 1 {
			return segs[0].track
		}
		return ""
	}
	out := filepath.Join(p.dir, "musicbed.m4a")
	bedKey := []interface{}{"bed1", moodFade}
	for _, sg := range segs {
		bedKey = append(bedKey, sg.track, fileSig(sg.track), fmt.Sprintf("%.3f", sg.dur))
	}
	key := hashKey(bedKey...)
	if keyMatches(out, key) { // same tracks and timing as the last run
		return out
	}
	os.Remove(keyPath(out))
	args := []string{"-y"}
	var fc []string
	for i, sg := range segs {
		args = append(args, "-stream_loop", "-1", "-i", sg.track)
		fc = append(fc, fmt.Sprintf("[%d:a]aformat=sample_rates=44100:channel_layouts=stereo,atrim=0:%.3f,asetpts=N/SR/TB[m%d]", i, sg.dur, i))
	}
	prev := "[m0]"
	for i := 1; i < len(segs); i++ {
		label := fmt.Sprintf("[x%d]", i)
		if i == len(segs)-1 {
			label = "[bed]"
		}
		fc = append(fc, fmt.Sprintf("%s[m%d]acrossfade=d=%.2f:c1=tri:c2=tri%s", prev, i, moodFade, label))
		prev = label
	}
	args = append(args, "-filter_complex", strings.Join(fc, ";"), "-map", "[bed]",
		"-c:a", "aac", "-b:a", "160k", out)
	if err := ffx.Run("ffmpeg", args...); err != nil {
		st.update(p, func() { p.addLog("موسيقى المزاج فشلت (%v)، بنستخدم المقطوعة الواحدة", err) })
		return ""
	}
	writeKey(out, key)
	st.update(p, func() { p.addLog("موسيقى المزاج: %d مقطع", len(segs)) })
	return out
}

func registerMoodRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/music/moods", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]interface{}{"moods": moods, "tracks": st.loadTrackMoods()})
	})
	mux.HandleFunc("POST /api/music/mood", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Mood string }
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := st.setTrackMood(in.Name, in.Mood); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/projects/{id}/moods", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		sm := []string{}
		for _, sc := range p.Scenes {
			m := sc.Mood
			if m == "" {
				m = moodOf(sc.Text)
			}
			sm = append(sm, m)
		}
		writeJSON(w, map[string]interface{}{"enabled": p.MoodMusic, "scenes": sm, "moods": moods})
	})
	mux.HandleFunc("POST /api/projects/{id}/moods", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var in struct {
			Enabled *bool  `json:"enabled"`
			Scene   *int   `json:"scene"`
			Mood    string `json:"mood"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		err := st.editScenes(p, func(sc []*Scene) ([]*Scene, error) {
			if in.Scene != nil {
				if *in.Scene < 0 || *in.Scene >= len(sc) {
					return nil, errors.New("مفيش مشهد بالرقم ده: حدّث الصفحة وجرب تاني")
				}
				if in.Mood != "" && !validMood(in.Mood) {
					return nil, errors.New("unknown mood")
				}
				sc[*in.Scene].Mood = in.Mood
			}
			if in.Enabled != nil {
				p.MoodMusic = *in.Enabled
			}
			return sc, nil
		})
		if err != nil {
			code := 400
			if errors.Is(err, errBusy) {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
}

func init() { extraRoutes = append(extraRoutes, registerMoodRoutes) }

var _ = strconv.Itoa
