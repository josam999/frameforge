package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var transitions = map[string]bool{
	"fade": true, "fadeblack": true, "fadewhite": true, "dissolve": true,
	"slideleft": true, "slideright": true, "slideup": true, "slidedown": true,
	"wipeleft": true, "wiperight": true, "wipeup": true, "wipedown": true,
	"circleopen": true, "circleclose": true, "radial": true,
	"smoothleft": true, "smoothright": true,
}

// runTimeout stops a stuck ffmpeg so a project cannot hang forever.
const runTimeout = 20 * time.Minute

// run executes a command and, on failure, returns an error that carries the
// last lines of its stderr so the dashboard log shows the real reason.
// ffThreads caps ffmpeg threads (0 = default). Set from the performance profile.
var ffThreads atomic.Int32

func run(name string, args ...string) error {
	if n := ffThreads.Load(); name == "ffmpeg" && n > 0 {
		t := strconv.Itoa(int(n))
		args = append([]string{"-threads", t, "-filter_threads", t, "-filter_complex_threads", t}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var tb tailBuffer
	cmd.Stderr = &tb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s timed out after %s", name, runTimeout)
		}
		if msg := tb.lastLines(3); msg != "" {
			return fmt.Errorf("%s: %w (%s)", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func probeDuration(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "quiet",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// runPipeline is the full job: plan -> assets -> voice -> render.
func (st *Store) runPipeline(p *Project) {
	defer func() {
		if r := recover(); r != nil {
			st.update(p, func() {
				p.Status, p.Error = "failed", fmt.Sprint(r)
			})
		}
	}()

	st.update(p, func() {
		p.Status, p.Error = "planning", ""
		p.cancelReq = false
		p.Output = ""
		p.addLog("run started")
	})
	// Plan once. Re-runs keep the existing scenes so per-scene edits
	// (keywords, voice, length) and fetched footage survive.
	if len(p.Scenes) == 0 {
		if err := planScenes(st, p); err != nil {
			st.update(p, func() { p.Status, p.Error = "failed", err.Error() })
			return
		}
	} else {
		st.update(p, func() { p.addLog("re-run: keeping %d planned scenes", len(p.Scenes)) })
	}
	if len(p.Scenes) == 0 {
		st.update(p, func() { p.Status, p.Error = "failed", "no scenes" })
		return
	}

	if st.stopIfCancelled(p) {
		return
	}
	st.update(p, func() { p.Status = "assets" })
	for _, sc := range p.Scenes {
		if st.cancelRequested(p) {
			break
		}
		if sc.Media == "" {
			st.fetchSceneAsset(p, sc)
		}
	}
	if st.stopIfCancelled(p) {
		return
	}

	st.update(p, func() { p.Status = "voice" })
	for i, sc := range p.Scenes {
		if st.cancelRequested(p) {
			break
		}
		st.narrateScene(p, sc, i)
	}
	if st.stopIfCancelled(p) {
		return
	}
	st.update(p, func() { p.addLog("narration ready") })

	st.update(p, func() { p.Status = "rendering" })
	out, err := st.render(p)
	if st.stopIfCancelled(p) {
		return
	}
	if err != nil {
		st.update(p, func() {
			p.Status, p.Error = "failed", err.Error()
			p.addLog("render failed: %v", err)
		})
		return
	}
	st.finishUsage(p, out)
	st.update(p, func() {
		p.Status = "done"
		p.Output = out
		p.addLog("done: %s", out)
	})
}

// makeWhoosh synthesizes the transition whoosh with ffmpeg.
func (st *Store) makeWhoosh() (string, error) {
	path := filepath.Join(st.dir, "cache", "whoosh.wav")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	err := run("ffmpeg", "-y",
		"-f", "lavfi", "-i", "anoisesrc=color=pink:duration=0.8:amplitude=0.7",
		"-af", "lowpass=f=1800,"+
			"afade=t=in:st=0:d=0.25:curve=tri,"+
			"afade=t=out:st=0.45:d=0.35:curve=tri",
		path)
	return path, err
}

func wrapText(s string, width int) string {
	words := strings.Fields(s)
	var lines []string
	cur := ""
	for _, wd := range words {
		if cur == "" {
			cur = wd
			continue
		}
		if len([]rune(cur))+1+len([]rune(wd)) > width {
			lines = append(lines, cur)
			cur = wd
		} else {
			cur += " " + wd
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}

// sceneClip renders one scene's visual track, trimming the interesting part
// of stock footage (middle segment) to the narration length.
func (st *Store) sceneClip(p *Project, sc *Scene, i int, captions bool) (string, error) {
	s := st.effective(p)
	w, h := s.frameSize()
	pf := s.perf()

	dur := sceneDur(sc)
	scenes := p.Scenes
	_ = scenes

	out := filepath.Join(p.dir, fmt.Sprintf("clip_%03d.mp4", i))
	vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,"+
		"crop=%d:%d,fps=%d,setsar=1,format=yuv420p", w, h, w, h, pf.fps)
	if captions {
		capFile := filepath.Join(p.dir, fmt.Sprintf("cap_%03d.txt", i))
		widthChars := 34
		if w < h {
			widthChars = 24
		}
		if err := os.WriteFile(capFile, []byte(wrapText(sc.Text, widthChars)), 0o644); err != nil {
			return "", err
		}
		fontSize := s.CaptionFontSize
		if fontSize <= 0 {
			fontSize = int(float64(h) * 0.045)
		}
		vf += fmt.Sprintf(",drawtext=textfile=%s:fontsize=%d:fontcolor=white:"+
			"borderw=2:bordercolor=black:x=(w-text_w)/2:y=h-text_h-%d",
			capFile, fontSize, int(float64(h)*0.08))
	}

	if sc.MediaKind == "video" {
		// short clips freeze on the last frame instead of ending early
		vf += fmt.Sprintf(",tpad=stop_mode=clone:stop_duration=%.3f", dur)
	}
	media := filepath.Join(p.dir, sc.Media)
	args := []string{"-y"}
	if sc.MediaKind == "video" {
		// trim the middle segment, long clips never play in full
		ss := 0.0
		if md, err := probeDuration(media); err == nil && md > dur {
			ss = (md - dur) / 2
		}
		args = append(args, "-ss", fmt.Sprintf("%.3f", ss), "-i", media, "-t", fmt.Sprintf("%.3f", dur))
	} else {
		args = append(args, "-loop", "1", "-i", media, "-t", fmt.Sprintf("%.3f", dur))
	}
	args = append(args, "-vf", vf, "-an", "-c:v", "libx264", "-preset", pf.preset,
		"-crf", strconv.Itoa(pf.crf), out)
	return out, run("ffmpeg", args...)
}

// render joins the scene clips with xfade transitions and mixes narration,
// whoosh hits and optional music (with ducking), loudness-normalized.
func (st *Store) render(p *Project) (string, error) {
	out, err := st.renderOnce(p, false)
	if err != nil && st.effective(p).CaptionsEnabled && st.effective(p).CaptionStyle != capClassic && assAvailable() {
		st.update(p, func() { p.addLog("styled captions failed (%v), retrying with classic captions", err) })
		return st.renderOnce(p, true)
	}
	return out, err
}

// renderOnce renders the video. classic forces the old drawtext captions.
func (st *Store) renderOnce(p *Project, classic bool) (string, error) {
	s := st.effective(p)
	useASS := s.CaptionsEnabled && !classic && s.CaptionStyle != capClassic && assAvailable()
	transition := s.Transition
	if !transitions[transition] {
		transition = "fade"
	}
	pf := s.perf()
	ffThreads.Store(int32(pf.threads))

	n := len(p.Scenes)
	clips := make([]string, n)
	captions := s.CaptionsEnabled && !useASS
	for i, sc := range p.Scenes {
		out, err := st.sceneClip(p, sc, i, captions)
		if err != nil && captions {
			st.update(p, func() { p.addLog("captions failed (fonts?), continuing without") })
			captions = false
			out, err = st.sceneClip(p, sc, i, false)
		}
		if err != nil {
			return "", fmt.Errorf("scene %d clip: %w", i+1, err)
		}
		clips[i] = out
		st.update(p, func() { p.addLog("rendered scene %d/%d", i+1, n) })
	}

	t := s.TransitionDuration
	if t < 0.2 {
		t = 0.2
	}
	durs := make([]float64, n)
	for i, sc := range p.Scenes {
		d := sceneDur(sc)
		durs[i] = d
		if d/2 < t {
			t = d / 2
		}
	}
	starts := make([]float64, n)
	for i := 1; i < n; i++ {
		starts[i] = starts[i-1] + durs[i-1] - t
	}
	total := starts[n-1] + durs[n-1]

	args := []string{"-y"}
	for _, c := range clips {
		args = append(args, "-i", c)
	}
	for _, sc := range p.Scenes {
		args = append(args, "-i", filepath.Join(p.dir, sc.narration))
	}
	// input indices: clips 0..n-1, narrations n..2n-1, then whoosh, then music
	musicIdx := -1
	whooshPath := ""
	if s.SfxEnabled && n > 1 {
		if wsh, err := st.makeWhoosh(); err == nil {
			whooshPath = wsh
			args = append(args, "-i", wsh)
		}
	}
	musicFile := st.musicFile(s)
	if bed := st.buildMoodBed(p, s, starts, durs, total); bed != "" {
		musicFile = bed
	}
	if musicFile != "" {
		musicIdx = 2*n + 1
		if whooshPath == "" {
			musicIdx = 2 * n
		}
		args = append(args, "-i", musicFile)
	}

	var fc []string
	vmap := "0:v"
	if n > 1 {
		prev := "[0:v]"
		for k := 1; k < n; k++ {
			label := "[vx]"
			if k != n-1 {
				label = fmt.Sprintf("[v%d]", k)
			}
			fc = append(fc, fmt.Sprintf("%s[%d:v]xfade=transition=%s:duration=%.3f:offset=%.3f%s",
				prev, k, transition, t, starts[k], label))
			prev = label
		}
		vmap = "[vx]"
	}
	if useASS {
		w, h := s.frameSize()
		font := s.CaptionFont
		arabic := arabicRe.MatchString(p.Script)
		if font == "" {
			var ok bool
			font, ok = st.defaultCaptionFont(arabic)
			if !ok {
				st.update(p, func() {
					p.addLog("no Arabic font installed: install one in Settings > Fonts or captions may show boxes")
				})
			}
		}
		assPath := filepath.Join(p.dir, "captions.ass")
		script := buildASS(p.Scenes, starts, durs, capOpts{W: w, H: h, Style: s.CaptionStyle, Font: font,
			Size: s.CaptionFontSize, Color: s.CaptionColor, Highlight: s.CaptionHighlight})
		if err := os.WriteFile(assPath, []byte(script), 0o644); err != nil {
			return "", err
		}
		f := "ass=filename=" + ffEscape(assPath)
		if _, err := os.Stat(st.fontsDir()); err == nil {
			f += ":fontsdir=" + ffEscape(st.fontsDir())
		}
		in := "[0:v]"
		if n > 1 {
			in = "[vx]"
		}
		fc = append(fc, in+f+"[vout]")
		vmap = "[vout]"
	}

	duck := s.MusicDuck && musicIdx >= 0
	var mix, keyMix []string
	for i := range p.Scenes {
		delay := int(starts[i] * 1000)
		if duck {
			fc = append(fc, fmt.Sprintf("[%d:a]adelay=%d|%d,asplit=2[narr%d][key%d]", n+i, delay, delay, i, i))
			keyMix = append(keyMix, fmt.Sprintf("[key%d]", i))
		} else {
			fc = append(fc, fmt.Sprintf("[%d:a]adelay=%d|%d[narr%d]", n+i, delay, delay, i))
		}
		mix = append(mix, fmt.Sprintf("[narr%d]", i))
	}
	if whooshPath != "" {
		wi := 2 * n
		var parts strings.Builder
		for k := 1; k < n; k++ {
			parts.WriteString(fmt.Sprintf("[w%d]", k))
		}
		fc = append(fc, fmt.Sprintf("[%d:a]asplit=%d%s", wi, n-1, parts.String()))
		for k := 1; k < n; k++ {
			delay := int(starts[k] * 1000)
			fc = append(fc, fmt.Sprintf("[w%d]adelay=%d|%d,volume=%.2f[sfx%d]",
				k, delay, delay, s.SfxVolume, k))
			mix = append(mix, fmt.Sprintf("[sfx%d]", k))
		}
	}
	if musicIdx >= 0 {
		vol := s.MusicVolume
		if vol <= 0 {
			vol = 0.18
		}
		fadeSt := total - 2
		if fadeSt < 0 {
			fadeSt = 0
		}
		fc = append(fc, fmt.Sprintf("[%d:a]volume=%.2f,atrim=0:%.3f,afade=t=out:st=%.3f:d=2[mus]",
			musicIdx, vol, total, fadeSt))
		if !duck { // when ducking, [mus] feeds the sidechain and only [musd] is mixed
			mix = append(mix, "[mus]")
		}
	}

	if duck {
		// duck the music under the narration: sidechain compress [mus] by [key]
		fc = append(fc, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0[key]",
			strings.Join(keyMix, ""), len(keyMix)))
		fc = append(fc, "[mus][key]"+duckPreset(s.DuckPreset).filter()+"[musd]")
		mix = append(mix, "[musd]")
	}
	fc = append(fc, fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0[mix]",
		strings.Join(mix, ""), len(mix)))
	fc = append(fc, "[mix]loudnorm[aout]")

	outName := "output.mp4"
	outPath := filepath.Join(p.dir, outName)
	args = append(args, "-filter_complex", strings.Join(fc, ";"),
		"-map", vmap, "-map", "[aout]",
		"-c:v", "libx264", "-preset", pf.preset, "-crf", strconv.Itoa(pf.crf),
		"-c:a", "aac", "-b:a", "160k",
		"-movflags", "+faststart",
		"-t", fmt.Sprintf("%.3f", total), outPath)
	if err := run("ffmpeg", args...); err != nil {
		return "", err
	}
	if sn, err := writeSRT(p, starts, durs); err == nil {
		st.update(p, func() { p.Subtitles = sn; p.addLog("subtitles: %s", sn) })
	}
	st.applyBranding(p, outPath, s)
	return outName, nil
}
