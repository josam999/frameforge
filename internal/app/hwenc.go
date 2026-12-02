package app

import (
	"frameforge/internal/ffx"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Hardware video encoding is an option, never a requirement. We list the
// encoders this ffmpeg build has, run a real tiny test encode with each, and
// use the first that works. Any failure later falls back to libx264 for the
// rest of the run. "Tested on this device" is not "works everywhere": drivers
// and resolutions differ, so the dashboard says that.

type encoder struct {
	name  string
	hw    bool
	pre   []string // global ffmpeg args that must come before the inputs
	tail  string   // filter appended after the last video filter (e.g. hwupload)
	build func(crf int, preset string) []string
}

func softEncoder() encoder {
	return encoder{name: "libx264", build: func(crf int, preset string) []string {
		// yuv420p is forced: the ass caption filter can hand the encoder yuv444p,
		// which most phones and WhatsApp cannot play.
		return []string{"-c:v", "libx264", "-preset", preset, "-crf", strconv.Itoa(crf), "-pix_fmt", "yuv420p"}
	}}
}

// args returns the codec arguments for a profile.
func (e encoder) args(pf perfSpec) []string { return e.build(pf.crf, pf.preset) }

func hwCandidates() []encoder {
	q := func(crf int) string { return strconv.Itoa(crf) }
	return []encoder{
		{name: "h264_nvenc", hw: true, build: func(crf int, _ string) []string {
			return []string{"-c:v", "h264_nvenc", "-preset", "p1", "-rc", "vbr", "-cq", q(crf), "-b:v", "0"}
		}},
		{name: "h264_videotoolbox", hw: true, build: func(crf int, _ string) []string {
			v := 100 - crf*2
			if v < 30 {
				v = 30
			}
			return []string{"-c:v", "h264_videotoolbox", "-q:v", strconv.Itoa(v)}
		}},
		{name: "h264_qsv", hw: true, build: func(crf int, _ string) []string {
			return []string{"-c:v", "h264_qsv", "-preset", "veryfast", "-global_quality", q(crf)}
		}},
		{name: "h264_amf", hw: true, build: func(crf int, _ string) []string {
			return []string{"-c:v", "h264_amf", "-quality", "speed", "-rc", "cqp", "-qp_i", q(crf), "-qp_p", q(crf)}
		}},
		{name: "h264_vaapi", hw: true, pre: []string{"-vaapi_device", "/dev/dri/renderD128"},
			tail: "format=nv12,hwupload", build: func(crf int, _ string) []string {
				return []string{"-c:v", "h264_vaapi", "-qp", q(crf)}
			}},
	}
}

// hwState is the cached result of the device test.
type hwState struct {
	mu       sync.Mutex
	probed   bool
	listed   []string // hardware H.264 encoders this ffmpeg build contains
	working  *encoder // the first one whose test encode succeeded
	failed   bool     // a real render failed with it: stay on software
	testedAt time.Time
	force    *encoder // tests inject an encoder here
}

// probe lists and tests the hardware encoders.
func (h *hwState) probe() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.probeLocked()
}

func (h *hwState) probeLocked() {
	h.probed, h.failed, h.working, h.listed = true, false, nil, nil
	h.testedAt = time.Now()
	out, err := ffx.RunOut("ffmpeg", "-hide_banner", "-encoders")
	if err != nil {
		return
	}
	for _, c := range hwCandidates() {
		if !strings.Contains(out, c.name) {
			continue
		}
		h.listed = append(h.listed, c.name)
		if h.working != nil {
			continue
		}
		if testEncode(c) == nil {
			cc := c
			h.working = &cc
		}
	}
}

// testEncode encodes half a second of test video with e and throws it away.
func testEncode(e encoder) error {
	vf := "format=yuv420p"
	if e.tail != "" {
		vf += "," + e.tail
	}
	args := append([]string{"-hide_banner", "-v", "error", "-y"}, e.pre...)
	args = append(args, "-f", "lavfi", "-i", "color=c=black:s=320x240:r=24:d=0.5", "-vf", vf)
	args = append(args, e.build(26, "veryfast")...)
	args = append(args, "-f", "null", "-")
	return ffx.RunFor(20*time.Second, "ffmpeg", args...)
}

// pick returns the encoder to use for these settings.
func (st *Store) activeEncoder(s Settings) encoder {
	if !s.HWEncode {
		return softEncoder()
	}
	h := &st.hw
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.force != nil && !h.failed {
		return *h.force
	}
	if !h.probed {
		h.probeLocked()
	}
	if h.working != nil && !h.failed {
		return *h.working
	}
	return softEncoder()
}

// hwFailed records that a real render failed with the hardware encoder.
func (st *Store) hwFailed() {
	st.hw.mu.Lock()
	st.hw.failed = true
	st.hw.mu.Unlock()
}

type hwView struct {
	Enabled bool     `json:"enabled"`
	Tested  bool     `json:"tested"`
	Listed  []string `json:"listed"`
	Working string   `json:"working"`
	Failed  bool     `json:"failed"`
	At      string   `json:"tested_at,omitempty"`
	Note    string   `json:"note"`
}

func (st *Store) hwView(retest bool) hwView {
	if retest {
		st.hw.probe()
	}
	st.mu.Lock()
	on := st.Settings.HWEncode
	st.mu.Unlock()
	h := &st.hw
	h.mu.Lock()
	defer h.mu.Unlock()
	v := hwView{Enabled: on, Tested: h.probed, Listed: h.listed, Failed: h.failed,
		Note: "الدعم اتجرب على جهازك بس، مش مضمون على كل الأجهزة. لو فشل بيرجع للتشفير العادي لوحده."}
	if v.Listed == nil {
		v.Listed = []string{}
	}
	if h.working != nil {
		v.Working = h.working.name
	}
	if h.probed {
		v.At = h.testedAt.Format(time.RFC3339)
	}
	return v
}

func registerHWRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/encoders", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.hwView(false))
	})
	mux.HandleFunc("POST /api/encoders/test", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.hwView(true))
	})
}

func init() { extraRoutes = append(extraRoutes, registerHWRoutes) }
