// Command clipforge turns a long video into short vertical clips with burned Arabic captions.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"frameforge/internal/clips"
)

type sidecarOut struct {
	Language string       `json:"language"`
	Duration float64      `json:"duration"`
	Model    string       `json:"model"`
	Words    []clips.Word `json:"words"`
}

type clipResult struct {
	File     string  `json:"file"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Duration float64 `json:"duration"`
	Words    int     `json:"words"`
	Score    float64 `json:"score"`
	Bytes    int64   `json:"bytes"`
	Text     string  `json:"text"`
}

type report struct {
	Input      string       `json:"input"`
	Language   string       `json:"language"`
	SourceSecs float64      `json:"source_seconds"`
	Model      string       `json:"model"`
	TotalWords int          `json:"total_words"`
	Candidates int          `json:"candidates"`
	Clips      []clipResult `json:"clips"`
}

func main() {
	var (
		input      = flag.String("input", "", "source video or audio file")
		out        = flag.String("out", "clips", "output directory")
		n          = flag.Int("clips", 3, "how many clips to produce")
		minLen     = flag.Float64("min", 18, "minimum clip length in seconds")
		maxLen     = flag.Float64("max", 45, "maximum clip length in seconds")
		gap        = flag.Float64("gap", 0.55, "pause length that splits a candidate, in seconds")
		chunkWords = flag.Int("chunk-words", 2, "words per caption event")
		python     = flag.String("python", "python3", "python interpreter that has faster-whisper")
		sidecar    = flag.String("sidecar", "sidecar/asr.py", "path to the ASR sidecar script")
		model      = flag.String("model", "small", "whisper model size")
		lang       = flag.String("lang", "ar", "spoken language")
		refresh    = flag.Bool("refresh", false, "re-transcribe even if cached words exist")
		fit        = flag.Bool("fit", false, "keep the whole frame over a blurred background instead of centre-cropping")
		fix        = flag.String("fix", "", `name corrections as "heard=shown,heard=shown"`)
		anim       = flag.String("anim", clips.AnimPop, "caption animation: pop (words pop one at a time) or none")
	)
	flag.Parse()
	if *input == "" {
		fmt.Fprintln(os.Stderr, "clipforge: -input is required")
		os.Exit(2)
	}
	if err := run(context.Background(), *input, *out, *n, *minLen, *maxLen, *gap,
		*chunkWords, *python, *sidecar, *model, *lang, *refresh, *fit, *fix, *anim); err != nil {
		fmt.Fprintln(os.Stderr, "clipforge:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, input, out string, n int, minLen, maxLen, gap float64,
	chunkWords int, python, sidecar, model, lang string, refresh, fit bool, fix, anim string) error {

	work := filepath.Join(out, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	wordsPath := filepath.Join(work, "words.json")

	if _, err := os.Stat(wordsPath); refresh || err != nil {
		wav := filepath.Join(work, "audio.wav")
		r := clips.NewRenderer()
		if err := r.ExtractAudio(ctx, input, wav); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, python, sidecar,
			"--wav", wav, "--out", wordsPath, "--model", model, "--lang", lang)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("asr sidecar: %w", err)
		}
	}

	raw, err := os.ReadFile(wordsPath)
	if err != nil {
		return err
	}
	var tr sidecarOut
	if err := json.Unmarshal(raw, &tr); err != nil {
		return fmt.Errorf("read %s: %w", wordsPath, err)
	}

	tr.Words = clips.Dedupe(tr.Words)
	tr.Words = clips.FixNames(tr.Words, clips.ParseFixes(fix))

	candidates := clips.Segment(tr.Words, minLen, maxLen, gap)
	picked := clips.Pick(candidates, n)

	r := clips.NewRenderer()
	r.Fit = fit
	rep := report{
		Input: input, Language: tr.Language, SourceSecs: tr.Duration,
		Model: tr.Model, TotalWords: len(tr.Words), Candidates: len(candidates),
	}
	for i, c := range picked {
		assPath := filepath.Join(work, fmt.Sprintf("clip_%02d.ass", i+1))
		subs := clips.ASS(c.Words, c.Start, chunkWords)
		if anim == clips.AnimPop {
			subs = clips.ASSPop(c.Words, c.Start, chunkWords)
		}
		if err := os.WriteFile(assPath, []byte(subs), 0o644); err != nil {
			return err
		}
		clipPath := filepath.Join(out, fmt.Sprintf("clip_%02d.mp4", i+1))
		if err := r.Render(ctx, input, c, assPath, clipPath); err != nil {
			return err
		}
		var size int64
		if st, err := os.Stat(clipPath); err == nil {
			size = st.Size()
		}
		rep.Clips = append(rep.Clips, clipResult{
			File: clipPath, Start: c.Start, End: c.End, Duration: c.Duration(),
			Words: len(c.Words), Score: c.Score, Bytes: size, Text: c.Text(),
		})
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(rep)
}
