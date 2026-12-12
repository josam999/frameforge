package app

import (
	"fmt"
	"frameforge/internal/ffx"
	"net/http"
	"path/filepath"
)

// Per-video report: how long the video is, what services went into it and a
// rough cost per service. Counters are filled as the pipeline runs and saved
// with the project, so the report survives restarts.

type Usage struct {
	GeminiCalls    int     `json:"gemini_calls"`     // scene planning and copies
	ElevenChars    int     `json:"elevenlabs_chars"` // characters sent to ElevenLabs
	ElevenScenes   int     `json:"elevenlabs_scenes"`
	LocalTTSScenes int     `json:"local_tts_scenes"` // free Google TTS fallback
	EdgeScenes     int     `json:"edge_tts_scenes"`  // free Microsoft voice
	StockClips     int     `json:"stock_clips"`      // Pexels/Pixabay videos
	StockPhotos    int     `json:"stock_photos"`
	GeneratedCards int     `json:"generated_cards"` // scenes with no stock hit
	DurationSecs   float64 `json:"duration_secs"`
	Branded        bool    `json:"branded"`    // logo/intro/outro applied
	MoodMusic      bool    `json:"mood_music"` // mood-switched soundtrack
}

// Rough per-unit prices in USD. Stock footage and the local TTS are free.
const (
	costPerKiloChar   = 0.30  // ElevenLabs per 1000 characters
	costPerGeminiCall = 0.002 // Gemini Flash call
)

type costLine struct {
	Service string  `json:"service"`
	Detail  string  `json:"detail"`
	Cost    float64 `json:"cost"`
}

func (u Usage) costs() []costLine {
	var lines []costLine
	if u.ElevenChars > 0 {
		lines = append(lines, costLine{"ElevenLabs",
			fmt.Sprintf("%d حرف في %d مشهد", u.ElevenChars, u.ElevenScenes),
			float64(u.ElevenChars) / 1000 * costPerKiloChar})
	}
	if u.GeminiCalls > 0 {
		lines = append(lines, costLine{"Gemini",
			fmt.Sprintf("%d طلب", u.GeminiCalls), float64(u.GeminiCalls) * costPerGeminiCall})
	}
	if u.StockClips+u.StockPhotos > 0 {
		lines = append(lines, costLine{"Pexels/Pixabay",
			fmt.Sprintf("%d فيديو + %d صورة", u.StockClips, u.StockPhotos), 0})
	}
	if u.LocalTTSScenes > 0 {
		lines = append(lines, costLine{"Google TTS (مجاني)",
			fmt.Sprintf("%d مشهد", u.LocalTTSScenes), 0})
	}
	if u.EdgeScenes > 0 {
		lines = append(lines, costLine{"صوت Microsoft (مجاني)",
			fmt.Sprintf("%d مشهد", u.EdgeScenes), 0})
	}
	return lines
}

func (u Usage) total() float64 {
	t := 0.0
	for _, l := range u.costs() {
		t += l.Cost
	}
	return t
}

func (p *Project) use() *Usage {
	if p.Usage == nil {
		p.Usage = &Usage{}
	}
	return p.Usage
}

// finishUsage fills the fields known only when the render is done.
func (st *Store) finishUsage(p *Project, outName string) {
	st.update(p, func() {
		u := p.use()
		if d, err := ffx.ProbeDuration(filepath.Join(p.dir, outName)); err == nil {
			u.DurationSecs = d
		}
		b := st.loadBrand()
		u.Branded = b.active() && !p.BrandOff
		u.MoodMusic = p.MoodMusic
	})
}

func registerReportRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/projects/{id}/report", func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		p, ok := st.Projects[r.PathValue("id")]
		if !ok {
			st.mu.Unlock()
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var u Usage
		if p.Usage != nil {
			u = *p.Usage
		}
		st.mu.Unlock()
		writeJSON(w, map[string]interface{}{
			"usage": u,
			"lines": u.costs(),
			"total": u.total(),
			"note":  "التكلفة تقدير تقريبي — الفاتورة الحقيقية من حسابك عند كل خدمة.",
		})
	})
}

func init() { extraRoutes = append(extraRoutes, registerReportRoutes) }
