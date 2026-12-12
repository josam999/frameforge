package app

import (
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var transitions = map[string]bool{
	"fade": true, "fadeblack": true, "fadewhite": true, "dissolve": true,
	"slideleft": true, "slideright": true, "slideup": true, "slidedown": true,
	"wipeleft": true, "wiperight": true, "wipeup": true, "wipedown": true,
	"circleopen": true, "circleclose": true, "radial": true,
	"smoothleft": true, "smoothright": true,
}

// run executes a command and, on failure, returns an error that carries the
// last lines of its stderr so the dashboard log shows the real reason.
// runPipeline is the full job: plan -> assets -> voice -> render.
func (st *Store) runPipeline(p *Project) {
	started := time.Now()
	// A run that is cancelled or fails half way still leaves its temp files
	// behind, and on a phone a half-written clip is real disk. Clean this
	// project's folder however the run ends.
	defer st.sweepProject(p)
	defer func() {
		s := time.Since(started).Seconds()
		st.update(p, func() {
			switch p.Status {
			case "done":
				p.addLog("خلص في %s", roughTime(s))
			case "failed":
				p.addLog("وقف بعد %s", roughTime(s))
			}
		})
	}()
	defer func() {
		if r := recover(); r != nil {
			st.update(p, func() {
				p.Status, p.Error = "failed", fmt.Sprint(r)
			})
		}
	}()

	st.update(p, func() {
		p.Status, p.Error, p.Warning, p.voiceFailed = "planning", "", "", 0
		p.cancelReq = false
		p.Output = ""
		p.resetProgress()
		p.addLog("بدأ التنفيذ")
	})
	// Plan once. Re-runs keep the existing scenes so per-scene edits
	// (keywords, voice, length) and fetched footage survive.
	if len(p.Scenes) == 0 {
		st.stageBegin(p, "planning", 1)
		if err := planScenes(st, p); err != nil {
			st.update(p, func() { p.markActive("failed"); p.Status, p.Error = "failed", err.Error() })
			return
		}
		st.stageEnd(p, "planning", "done")
	} else {
		st.update(p, func() {
			p.stage("planning").State = "skipped"
			p.addLog("إعادة تشغيل: بنستخدم %d مشهد متخطّطين", len(p.Scenes))
		})
	}
	if len(p.Scenes) == 0 {
		st.update(p, func() {
			p.markActive("failed")
			p.Status, p.Error = "failed", "مفيش مشاهد: اكتب جملة واحدة على الأقل في السكريبت"
		})
		return
	}

	if st.stopIfCancelled(p) {
		return
	}
	// A long script takes a long time: say so before the wait starts, not after,
	// and keep saying it as the real pace becomes measurable.
	eff := st.effective(p)
	est := renderEstimate(p.Scenes, eff)
	if est != "" {
		st.update(p, func() { p.addLog("%s", est) })
	}
	video, _, _, _ := estimateSeconds(p.Scenes, eff)
	stopETA := st.liveETA(p, started, video)
	defer stopETA()
	st.update(p, func() { p.Status = "assets" })
	st.stageBegin(p, "assets", len(p.Scenes))
	// Stock search needs English tags, so every Arabic scene keyword has to be
	// translated. Doing that one scene at a time was the longest part of a long
	// render, so it happens here, six at a time, before the asset loop.
	kws := make([]string, 0, len(p.Scenes))
	for _, sc := range p.Scenes {
		if sc.Keywords == "" {
			sc.Keywords = keywordsOf(sc.Text)
		}
		kws = append(kws, sc.Keywords)
	}
	if fetched, failed := st.tr.prefetch(kws); fetched > 0 || len(failed) > 0 {
		st.update(p, func() {
			if fetched > 0 {
				p.addLog("ترجمة كلمات المشاهد: %d كلمة جديدة اترجمت", fetched)
			}
			if len(failed) > 0 {
				p.addLog("تنبيه: %d مشهد تعذّرت ترجمة كلماته وهيتعمل كارت لون لحد ما الترجمة ترجع", len(failed))
			}
		})
	}
	for _, sc := range p.Scenes {
		if st.cancelRequested(p) {
			break
		}
		had := sc.Media != ""
		if !had {
			st.fetchSceneAsset(p, sc)
		}
		st.stageStep(p, "assets", had)
	}
	if st.stopIfCancelled(p) {
		return
	}
	st.stageEnd(p, "assets", "done")

	st.update(p, func() { p.Status = "voice" })
	st.stageBegin(p, "voice", len(p.Scenes))
	cachedVoice := 0
	for i, sc := range p.Scenes {
		if st.cancelRequested(p) {
			break
		}
		reused := st.narrateScene(p, sc, i)
		if reused {
			cachedVoice++
		}
		st.stageStep(p, "voice", reused)
	}
	if st.stopIfCancelled(p) {
		return
	}
	st.stageEnd(p, "voice", "done")
	st.update(p, func() {
		p.addLog("التعليق الصوتي جاهز (%d من %d من الكاش)", cachedVoice, len(p.Scenes))
	})

	if msg := st.checkDisk(p); msg != "" {
		st.update(p, func() {
			p.markActive("failed")
			p.Status, p.Error = "failed", msg
			p.addLog("%s", msg)
		})
		return
	}
	st.update(p, func() { p.Status = "rendering" })
	out, err := st.render(p)
	if st.stopIfCancelled(p) {
		return
	}
	if err != nil {
		st.update(p, func() {
			p.markActive("failed")
			p.Status, p.Error = "failed", err.Error()
			p.addLog("الرندر فشل: %v", err)
		})
		return
	}
	st.finishUsage(p, out)
	st.update(p, func() {
		if p.voiceFailed > 0 {
			p.Warning = fmt.Sprintf("%d من %d مشهد من غير تعليق صوتي (ساكتين): راجع إعدادات الصوت والمفاتيح وشغّل تاني", p.voiceFailed, len(p.Scenes))
			p.addLog("تنبيه: %s", p.Warning)
		}
		p.Output = out
	})
	total, _ := ffx.ProbeDuration(filepath.Join(p.dir, out))
	// the post pack and the other formats are part of finishing: the project only
	// reads as done once they exist, so a finished-looking project always has its meta
	st.afterDone(p, filepath.Join(p.dir, out), total)
	st.update(p, func() {
		p.markActive("done")
		p.Status = "done"
		p.addLog("خلصنا: %s", out)
	})
}

// makeWhoosh synthesizes the transition whoosh with ffmpeg.
func (st *Store) makeWhoosh() (string, error) {
	path := filepath.Join(st.dir, "cache", "whoosh.wav")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	err := ffx.Run("ffmpeg", "-y",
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
// of stock footage (middle segment) to the narration length. The clip is a
// cached stage: when the media, text, length and encode settings are the same
// as last time the existing file is reused (reused=true) and ffmpeg never runs.
func (st *Store) sceneClip(p *Project, sc *Scene, i int, captions bool) (path string, reused bool, err error) {
	s := st.effective(p)
	w, h := s.frameSize()
	pf := s.perf().intermediate()
	enc := st.activeEncoder(s)

	dur := sceneDur(sc)
	out := filepath.Join(p.dir, fmt.Sprintf("clip_%03d.mp4", i))
	media := filepath.Join(p.dir, sc.Media)
	fontSize := s.CaptionFontSize
	if fontSize <= 0 {
		fontSize = int(float64(h) * captionSizeRatio)
	}
	// Optional looks: more than one stock shot per scene, slow zoom/pan on stills.
	var shots []string
	k := 1
	if s.MultiShot && sc.MediaKind == "video" {
		for _, e := range sc.Extra {
			if f := filepath.Join(p.dir, filepath.Base(e)); fileExists(f) {
				shots = append(shots, f)
			}
		}
		k = int(dur / shotLenFor(sc.Pacing)) // smart director pacing, 2.5s default
		if k > len(shots)+1 {
			k = len(shots) + 1
		}
		if k < 1 {
			k = 1
		}
	}
	kb := s.KenBurns && sc.MediaKind == "image"

	keyFor := func(e encoder) string {
		parts := []interface{}{"clip3", fileSig(media), sc.MediaKind, k, kb, i % 2, fmt.Sprintf("%.3f", dur),
			w, h, pf.fps, pf.crf, pf.preset, e.name, captions}
		for j := 0; j < k-1; j++ {
			parts = append(parts, fileSig(shots[j]))
		}
		if captions { // drawtext captions are part of the picture
			parts = append(parts, sc.Text, fontSize, s.CaptionFont)
		}
		return hashKey(parts...)
	}
	if keyMatches(out, keyFor(enc)) {
		return out, true, nil
	}
	os.Remove(keyPath(out)) // the file is about to change

	build := func(e encoder) ([]string, string, error) {
		norm := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,"+
			"crop=%d:%d,fps=%d,setsar=1,format=yuv420p", w, h, w, h, pf.fps)
		post := ""
		if captions {
			capFile := filepath.Join(p.dir, fmt.Sprintf("cap_%03d.txt", i))
			widthChars := 34
			if w < h {
				widthChars = 24
			}
			if err := os.WriteFile(capFile, []byte(wrapText(sc.Text, widthChars)), 0o644); err != nil {
				return nil, "", err
			}
			post += fmt.Sprintf("drawtext=textfile=%s:fontsize=%d:fontcolor=white:"+
				"borderw=2:bordercolor=black:x=(w-text_w)/2:y=h-text_h-%d",
				capFile, fontSize, int(float64(h)*0.08))
		}
		tmp := strings.TrimSuffix(out, ".mp4") + ".tmp.mp4"
		args := append([]string{"-y"}, e.pre...)
		if k > 1 {
			// several shots: each input is trimmed to its share, then joined with hard cuts
			seg := dur / float64(k)
			var fc []string
			var labels strings.Builder
			for j := 0; j < k; j++ {
				f := media
				if j > 0 {
					f = shots[j-1]
				}
				ss := 0.0
				if md, err := ffx.ProbeDuration(f); err == nil && md > seg {
					ss = (md - seg) / 2
				}
				args = append(args, "-ss", fmt.Sprintf("%.3f", ss), "-t", fmt.Sprintf("%.3f", seg), "-i", f)
				fc = append(fc, fmt.Sprintf("[%d:v]%s,tpad=stop_mode=clone:stop_duration=%.3f,trim=duration=%.3f,setpts=PTS-STARTPTS[s%d]",
					j, norm, seg, seg, j))
				labels.WriteString(fmt.Sprintf("[s%d]", j))
			}
			chain := ""
			if post != "" {
				chain += post
			}
			if e.tail != "" {
				if chain != "" {
					chain += ","
				}
				chain += e.tail
			}
			if chain == "" {
				chain = "null"
			}
			fc = append(fc, fmt.Sprintf("%sconcat=n=%d:v=1:a=0[cat]", labels.String(), k), "[cat]"+chain+"[vout]")
			args = append(args, "-filter_complex", strings.Join(fc, ";"), "-map", "[vout]", "-an")
			args = append(args, e.args(pf)...)
			args = append(args, tmp)
			return args, tmp, nil
		}
		vf := norm
		if sc.MediaKind == "video" {
			// short clips freeze on the last frame instead of ending early
			vf += fmt.Sprintf(",tpad=stop_mode=clone:stop_duration=%.3f", dur)
		}
		if kb {
			vf = kenBurnsFilter(w, h, pf.fps, dur, i)
		}
		if post != "" {
			vf += "," + post
		}
		if e.tail != "" {
			vf += "," + e.tail
		}
		if sc.MediaKind == "video" {
			// trim the middle segment, long clips never play in full
			ss := 0.0
			if md, err := ffx.ProbeDuration(media); err == nil && md > dur {
				ss = (md - dur) / 2
			}
			args = append(args, "-ss", fmt.Sprintf("%.3f", ss), "-i", media, "-t", fmt.Sprintf("%.3f", dur))
		} else if kb {
			args = append(args, "-i", media, "-t", fmt.Sprintf("%.3f", dur)) // zoompan makes the frames from one picture
		} else {
			args = append(args, "-loop", "1", "-i", media, "-t", fmt.Sprintf("%.3f", dur))
		}
		args = append(args, "-vf", vf, "-an")
		args = append(args, e.args(pf)...)
		args = append(args, tmp)
		return args, tmp, nil
	}
	key := keyFor(enc)
	args, tmp, err := build(enc)
	if err != nil {
		return "", false, err
	}
	cancelled := func() bool { return st.cancelRequested(p) }
	err = ffx.RunCancel(cancelled, "ffmpeg", args...)
	if err != nil && enc.hw {
		st.update(p, func() {
			p.addLog("المُرمِّز بالهاردوير %s فشل (%v)، هنستخدم السوفتوير", enc.name, err)
		})
		st.hwFailed()
		enc = softEncoder()
		key = keyFor(enc)
		if args, tmp, err = build(enc); err == nil {
			err = ffx.RunCancel(cancelled, "ffmpeg", args...)
		}
	}
	if err != nil {
		os.Remove(tmp)
		return "", false, err
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", false, err
	}
	writeKey(out, key)
	return out, false, nil
}

// renderOpts selects the fallbacks render() tries when a pass fails.
type renderOpts struct {
	classic bool // drawtext captions instead of styled ASS captions
	noBrand bool // skip the logo, intro and outro
}

// render joins the scene clips with xfade transitions and mixes narration,
// whoosh hits and optional music (with ducking), loudness-normalized.
// Fallbacks reuse the cached scene clips, so a retry costs one pass, not all.
func (st *Store) render(p *Project) (string, error) {
	s := st.effective(p)
	st.mu.Lock()
	off := p.BrandOff
	st.mu.Unlock()
	brandOn := !off && st.loadBrand().active()
	for _, f := range globTmp(p.dir) { // leftovers of a killed run
		os.Remove(f)
	}
	var o renderOpts
	out, err := st.renderOnce(p, o)
	if errors.Is(err, ffx.ErrCancelled) {
		return "", err
	}
	// Only a caption failure is worth a second pass: retrying anything else
	// costs a full re-encode and blames the captions for a full disk.
	if err != nil && s.CaptionsEnabled && s.CaptionStyle != capClassic && assAvailable() && captionError(err) {
		st.update(p, func() {
			p.addLog("الكابشن المنسّق فشل (%v)، بنجرب الكابشن العادي", err)
		})
		o.classic = true
		out, err = st.renderOnce(p, o)
	}
	if err != nil && brandOn {
		st.update(p, func() { p.addLog("الهوية فشلت (%v)، هنعمل الفيديو من غيرها", err) })
		o.noBrand = true
		out, err = st.renderOnce(p, o)
	}
	return out, err
}

// captionError reports whether an ffmpeg failure came from the styled
// captions (libass, the ASS script, a font) rather than from the media, the
// encoder or the disk.
func captionError(err error) bool {
	m := strings.ToLower(err.Error())
	for _, needle := range []string{"ass=", "libass", "font", "subtitle", "dialogue"} {
		if strings.Contains(m, needle) {
			return true
		}
	}
	return false
}

func globTmp(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, "*.tmp.mp4"))
	return m
}

// introLen is how long the intro runs (0 when there is none).
func (st *Store) introLen(b Brand) float64 {
	if b.Intro == "" {
		return 0
	}
	src := filepath.Join(st.brandDir(), b.Intro)
	if isImageFile(src) {
		return b.ImageSecs
	}
	d, _ := ffx.ProbeDuration(src)
	return d
}

// renderOnce renders the video in stages: scene clips (cached per scene), the
// main pass (cached as a whole, with the logo drawn in it), and the branding
// join of cached intro/outro segments by stream copy.
func (st *Store) renderOnce(p *Project, o renderOpts) (string, error) {
	s := st.effective(p)
	useASS := s.CaptionsEnabled && !o.classic && s.CaptionStyle != capClassic && assAvailable()
	transition := s.Transition
	if !transitions[transition] {
		transition = "fade"
	}
	pf := s.perf()
	ffx.SetThreads(pf.threads)
	enc := st.activeEncoder(s)
	fw, fh := s.frameSize()

	st.mu.Lock()
	off := p.BrandOff
	st.mu.Unlock()
	brand := st.loadBrand()
	brandOn := !o.noBrand && !off && brand.active()
	useLogo := brandOn && brand.Logo != ""
	needSeg := brandOn && (brand.Intro != "" || brand.Outro != "")

	n := len(p.Scenes)
	clips := make([]string, n)
	captions := s.CaptionsEnabled && !useASS
	st.stageBegin(p, "clips", n)
	if st.cancelRequested(p) {
		return "", nil
	}
	cachedClips := 0
	for i, sc := range p.Scenes {
		if st.cancelRequested(p) {
			return "", nil
		}
		out, reused, err := st.sceneClip(p, sc, i, captions)
		if err != nil && captions {
			// say "captions failed" only when dropping them is what fixes it;
			// otherwise the real reason (missing ffmpeg, unreadable media) is
			// what the log has to show
			out2, reused2, err2 := st.sceneClip(p, sc, i, false)
			if err2 == nil {
				st.update(p, func() { p.addLog("المشهد %d: الكابشن فشل (%v)، اتعمل من غيره", i+1, err) })
				out, reused, err = out2, reused2, nil
				captions = false
			} else {
				err = err2
			}
		}
		if err != nil {
			return "", fmt.Errorf("scene %d clip: %w", i+1, err)
		}
		clips[i] = out
		if reused {
			cachedClips++
		}
		st.stageStep(p, "clips", reused)
		st.update(p, func() {
			if reused {
				p.addLog("المشهد %d من %d: من الكاش", i+1, n)
			} else {
				p.addLog("اتعمل المشهد %d من %d", i+1, n)
			}
		})
	}
	st.stageEnd(p, "clips", "done")
	if st.cancelRequested(p) {
		return "", nil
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

	var inputs []string
	var inArgs []string
	addIn := func(path string) int {
		inArgs = append(inArgs, "-i", path)
		inputs = append(inputs, path)
		return len(inputs) - 1
	}
	for _, c := range clips {
		addIn(c)
	}
	for _, sc := range p.Scenes {
		addIn(filepath.Join(p.dir, sc.narration))
	}
	whooshPath, wi := "", -1
	if s.SfxEnabled && n > 1 {
		if wsh, err := st.makeWhoosh(); err == nil {
			whooshPath = wsh
			wi = addIn(wsh)
		}
	}
	musicIdx := -1
	musicFile := st.musicFile(s)
	if bed := st.buildMoodBed(p, s, starts, durs, total); bed != "" {
		musicFile = bed
	}
	if musicFile != "" {
		musicIdx = addIn(musicFile)
	}
	logoIdx := -1
	if useLogo {
		logo := filepath.Join(st.brandDir(), brand.Logo)
		inArgs = append(inArgs, "-loop", "1", "-i", logo)
		inputs = append(inputs, logo)
		logoIdx = len(inputs) - 1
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
			tr := transition
			if transitions[p.Scenes[k-1].Transition] { // smart director picked this boundary
				tr = p.Scenes[k-1].Transition
			}
			fc = append(fc, fmt.Sprintf("%s[%d:v]xfade=transition=%s:duration=%.3f:offset=%.3f%s",
				prev, k, tr, t, starts[k], label))
			prev = label
		}
		vmap = "[vx]"
	}
	assScript := ""
	if useASS {
		w, h := s.frameSize()
		font := s.CaptionFont
		arabic := arabicRe.MatchString(p.Script)
		if font == "" {
			var ok bool
			font, ok = st.defaultCaptionFont(arabic)
			if !ok {
				if _, err := st.installRecommendedFont("tajawal"); err == nil {
					font, ok = st.defaultCaptionFont(arabic)
					st.update(p, func() { p.addLog("مفيش خط عربي متسطّب: نزّلنا Tajawal للكابشن") })
				}
			}
			if !ok {
				st.update(p, func() {
					p.addLog("مفيش خط عربي ومحاولة التنزيل فشلت: سطّب خط من الإعدادات > الخطوط، وإلا الكابشن ممكن يطلع مربعات")
				})
			}
		}
		assPath := filepath.Join(p.dir, "captions.ass")
		assScript = buildASSDir(p.dir, p.Scenes, starts, durs, capOptsOf(s, w, h, font))
		if err := os.WriteFile(assPath, []byte(assScript), 0o644); err != nil {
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
	if useLogo { // the logo is drawn in this pass, no separate re-encode later
		in := vmap
		if !strings.HasPrefix(in, "[") {
			in = "[" + in + "]"
		}
		parts, lab := logoFilter(brand, in, logoIdx, fw)
		fc = append(fc, parts...)
		vmap = lab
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
	// 44.1 kHz stereo AAC everywhere, so intro/outro segments join by stream copy
	loudIdx := len(fc)
	fc = append(fc, "[mix]loudnorm,aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo[aout]")
	// loudnorm turns a fully silent mix (voice failed on every scene) into NaN
	// frames the aac encoder rejects; the retry below drops it for that case
	plainAout := "[mix]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo[aout]"

	outName := "output.mp4"
	outPath := filepath.Join(p.dir, outName)
	mainPath := outPath
	if needSeg {
		mainPath = filepath.Join(p.dir, "main.mp4")
	}
	tmpMain := mainPath + ".tmp.mp4"
	finish := func(e encoder, chain []string) []string {
		a := append([]string{"-y"}, e.pre...)
		a = append(a, inArgs...)
		f := append([]string{}, chain...)
		vm := vmap
		if e.tail != "" {
			in := vm
			if !strings.HasPrefix(in, "[") {
				in = "[" + in + "]"
			}
			f = append(f, in+e.tail+"[vhw]")
			vm = "[vhw]"
		}
		a = append(a, "-filter_complex", strings.Join(f, ";"), "-map", vm, "-map", "[aout]")
		a = append(a, e.args(pf)...)
		return append(a, "-c:a", "aac", "-b:a", "160k", "-movflags", "+faststart",
			"-t", fmt.Sprintf("%.3f", total), tmpMain)
	}
	keyFor := func(e encoder) string {
		parts := []interface{}{"main2", strings.Join(finish(e, fc), "\x01"), assScript}
		for _, f := range inputs {
			parts = append(parts, fileSig(f))
		}
		return hashKey(parts...)
	}

	// main pass
	st.stageBegin(p, "mix", 1)
	mainKey := keyFor(enc)
	if keyMatches(mainPath, mainKey) {
		st.update(p, func() { p.addLog("الفيديو الأساسي: من الكاش (مفيش حاجة اتغيرت)") })
		st.stageStep(p, "mix", true)
	} else {
		os.Remove(keyPath(mainPath))
		cancelNow := func() bool { return st.cancelRequested(p) }
		run := func(e encoder, chain []string) error {
			last := -1
			return ffx.RunProgressCancel(cancelNow, func(sec float64) {
				if pct := int(sec / total * 100); pct != last && total > 0 {
					last = pct
					st.stagePct(p, "mix", pct)
				}
			}, finish(e, chain)...)
		}
		err := run(enc, fc)
		if err != nil && enc.hw {
			st.update(p, func() {
				p.addLog("المُرمِّز بالهاردوير %s فشل (%v)، هنستخدم السوفتوير", enc.name, err)
			})
			st.hwFailed()
			enc = softEncoder()
			err = run(enc, fc)
		}
		if err != nil {
			// a silent mix makes loudnorm emit NaN frames; mix again without it
			fcPlain := append([]string(nil), fc...)
			fcPlain[loudIdx] = plainAout
			if rerr := run(enc, fcPlain); rerr == nil {
				st.update(p, func() { p.addLog("تطبيع الصوت فشل على صوت ساكت، اتدمج من غيره") })
				err = nil
			}
		}
		if err != nil {
			os.Remove(tmpMain)
			return "", err
		}
		if err := os.Rename(tmpMain, mainPath); err != nil {
			return "", err
		}
		mainKey = keyFor(enc)
		writeKey(mainPath, mainKey)
		st.stageStep(p, "mix", false)
	}
	st.stageEnd(p, "mix", "done")

	// branding join (intro/outro by stream copy)
	introDur := 0.0
	switch {
	case needSeg:
		st.stageBegin(p, "brand", 1)
		outKey := hashKey("out2", mainKey, fileSig(filepath.Join(st.brandDir(), brand.Intro)),
			fileSig(filepath.Join(st.brandDir(), brand.Outro)), brand.ImageSecs, fw, fh, pf.fps, pf.crf, pf.preset, enc.name)
		if keyMatches(outPath, outKey) {
			introDur = st.introLen(brand)
			st.update(p, func() { p.addLog("الهوية: من الكاش") })
			st.stageStep(p, "brand", true)
		} else {
			os.Remove(keyPath(outPath))
			d, err := st.joinBranding(p, brand, mainPath, outPath, fw, fh, pf, enc)
			if err != nil {
				st.update(p, func() {
					p.addLog("الإنترو/الآوتر فشل (%v)، الفيديو هيكمل من غيرهم", err)
				})
				tmp := outPath + ".tmp.mp4"
				if cerr := ffx.CopyFile(mainPath, tmp); cerr != nil {
					return "", cerr
				}
				if cerr := os.Rename(tmp, outPath); cerr != nil {
					return "", cerr
				}
			} else {
				introDur = d
				writeKey(outPath, outKey)
				st.update(p, func() { p.addLog("الهوية اتطبقت") })
			}
			st.stageStep(p, "brand", false)
		}
		st.stageEnd(p, "brand", "done")
	case useLogo:
		st.update(p, func() {
			p.addLog("الهوية اتطبقت (اللوجو اتـرسم في المرور الأساسي)")
		})
		st.stageEnd(p, "brand", "done")
	default:
		st.stageEnd(p, "brand", "skipped")
	}

	if sn, err := writeSRT(p, starts, durs); err == nil {
		if introDur > 0 { // the intro pushes every cue later
			sp := filepath.Join(p.dir, sn)
			if raw, rerr := os.ReadFile(sp); rerr == nil {
				os.WriteFile(sp, []byte(shiftSRT(string(raw), introDur)), 0o644)
			}
		}
		st.update(p, func() { p.Subtitles = sn; p.addLog("الترجمة: %s", sn) })
	}
	return outName, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// kenBurnsFilter turns one still picture into a slow zoom-in (even scenes) or
// a slow sideways drift (odd scenes). The picture is scaled up once, so the
// per-frame work is only a crop and a small scale.
func kenBurnsFilter(w, h, fps int, dur float64, idx int) string {
	n := int(dur*float64(fps)) + 1
	pre := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d", w*2, h*2, w*2, h*2)
	var zp string
	switch idx % 4 {
	case 0: // zoom in
		zp = fmt.Sprintf("zoompan=z='1+0.12*on/%d':x='(iw-iw/zoom)/2':y='(ih-ih/zoom)/2':d=%d:s=%dx%d:fps=%d", n, n, w, h, fps)
	case 1: // drift left to right
		zp = fmt.Sprintf("zoompan=z=1.14:x='(iw-iw/zoom)*on/%d':y='(ih-ih/zoom)/2':d=%d:s=%dx%d:fps=%d", n, n, w, h, fps)
	case 2: // zoom out
		zp = fmt.Sprintf("zoompan=z='1.12-0.12*on/%d':x='(iw-iw/zoom)/2':y='(ih-ih/zoom)/2':d=%d:s=%dx%d:fps=%d", n, n, w, h, fps)
	default: // drift right to left
		zp = fmt.Sprintf("zoompan=z=1.14:x='(iw-iw/zoom)*(1-on/%d)':y='(ih-ih/zoom)/2':d=%d:s=%dx%d:fps=%d", n, n, w, h, fps)
	}
	return pre + "," + zp + ",setsar=1,format=yuv420p"
}

// stockSceneSecs is what one scene's stock search and download costs on a
// normal connection: a search plus a few megabytes of video. The old estimate
// counted only local work, which is why a keyed run took much longer than the
// line promised.
const stockSceneSecs = 7.0

// profileFactor scales the per-scene work (asset, narration, clip) for the
// machine doing it. The 3 s a scene below was measured on a laptop-class CPU;
// a phone profile renders 480p with two threads and takes about two and a half
// times as long for the same scene.
func profileFactor(s Settings) float64 {
	// perf() resolves "auto" to the profile this machine will actually use, so
	// the factor follows the preset rather than the raw setting.
	switch s.perf().preset {
	case "ultrafast":
		return 2.5 // phone: 480p, two threads
	case "veryfast":
		return 1.5
	}
	return 1
}

// encodeSecsPerVideoSec is what the final mix costs per second of finished
// video. Measured on a 90-scene run on a single-core machine: 488 seconds of
// video were still encoding after three minutes twenty, so the old 0.15
// under-promised the longest stage of a big render by three times. The phone
// profile writes 480p, so it is a little cheaper per second of video.
func encodeSecsPerVideoSec(s Settings) float64 {
	if s.perf().preset == "ultrafast" {
		return 0.35
	}
	return 0.45
}

// stockConfigured reports whether a scene with no media will actually be
// downloaded instead of becoming a colour card.
func stockConfigured(s Settings) bool {
	if aiFootageConfigured(s) {
		return true
	}
	return (s.UsePexels && s.PexelsAPIKey != "") || (s.UsePixabay && s.PixabayAPIKey != "")
}

// estimateSeconds splits a run's time into the part that is measured (the local
// work) and the part that cannot be known in advance (the stock downloads), and
// returns the video length, the low and high ends of the range, and how many
// scenes will download.
func estimateSeconds(scenes []*Scene, s Settings) (video, lo, hi float64, fetch int) {
	words := 0
	for _, sc := range scenes {
		words += len(strings.Fields(sc.Text))
		if sc.Media == "" && stockConfigured(s) {
			fetch++
		}
	}
	video = float64(words) / 2.4 // Arabic narration runs at about 2.4 words a second
	local := profileFactor(s)*3*float64(len(scenes)) + encodeSecsPerVideoSec(s)*video
	download := float64(fetch) * stockSceneSecs
	return video, local + 0.6*download, local + 1.6*download, fetch
}

// renderEstimate is the sentence shown when a render will take more than a
// couple of minutes. The local numbers come from measured runs: about 3 seconds
// of work per scene (asset, narration, clip) and 0.15 seconds of encoding per
// second of video. Downloads are not measurable in advance, so the line gives a
// range that includes them instead of a floor that leaves them out: a line that
// promises less time than the run takes is worse than no line at all.
func renderEstimate(scenes []*Scene, s Settings) string {
	video, lo, hi, fetch := estimateSeconds(scenes, s)
	if hi < 180 {
		return ""
	}
	var when string
	if hi-lo < 15 { // nothing downloads: one number, not a range of one value
		when = "حوالي " + roughTime(hi)
	} else {
		when = "من " + roughTime(lo) + " لـ" + roughTime(hi)
	}
	line := fmt.Sprintf("تقدير: %d مشهد، الفيديو حوالي %s. الرندر هياخد %s.",
		len(scenes), roughTime(video), when)
	if fetch > 0 {
		line += fmt.Sprintf(" منهم %d مشهد هينزلوا لقطات من النت، ولو النت بطيء الوقت يزيد.", fetch)
	}
	return line + " سيبه شغال في الخلفية."
}

// liveETA replaces the opening guess with a number that is measured as the run
// goes: once scene clips start landing, the pace so far says more than any
// formula, so the log gets a corrected "about N left" line whenever the number
// moves by a quarter. It never reports less than the opening model still says,
// because a live line that under-promises is the same bug in a new place.
func (st *Store) liveETA(p *Project, started time.Time, video float64) (stop func()) {
	done := make(chan struct{})
	var once sync.Once
	eff := st.effective(p)
	factor, encode := profileFactor(eff), encodeSecsPerVideoSec(eff)
	go func() {
		t := time.NewTicker(45 * time.Second)
		defer t.Stop()
		last := 0.0
		for {
			select {
			case <-done:
				return
			case <-t.C:
				st.mu.Lock()
				total := len(p.Scenes)
				assetsDone := p.stage("assets").Done
				clipsDone := p.stage("clips").Done
				pct := p.percent()
				st.mu.Unlock()
				left := total - assetsDone
				if left < 0 {
					left = 0
				}
				videoLeft := 0.0
				if total > 0 {
					videoLeft = video * float64(left) / float64(total)
				}
				remain := factor*3*float64(left) + encode*videoLeft
				if clipsDone >= 2 {
					if m := time.Since(started).Seconds() / float64(clipsDone) * float64(total-clipsDone); m > remain {
						remain = m
					}
				}
				if remain < 15 {
					remain = 15
				}
				if last > 0 && math.Abs(remain-last) < 0.25*last {
					continue
				}
				last = remain
				st.update(p, func() {
					p.addLog("الباقي حوالي %s (%d%% خلص)", roughTime(remain), pct)
				})
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

// roughTime writes a duration the way a person says it.
func roughTime(sec float64) string {
	s := int(sec + 0.5)
	switch {
	case s >= 3600:
		return fmt.Sprintf("%d ساعة و%d دقيقة", s/3600, (s%3600)/60)
	case s < 60:
		return fmt.Sprintf("%d ثانية", s)
	case s%60 == 0:
		return fmt.Sprintf("%d دقيقة", s/60)
	}
	return fmt.Sprintf("%d دقيقة و%d ثانية", s/60, s%60)
}
