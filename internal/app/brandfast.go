package app

import (
	"fmt"
	"frameforge/internal/ffx"
	"os"
	"path/filepath"
	"strings"
)

// logoFilter draws the logo over the video label vin (e.g. "[vx]") and
// returns the filter parts plus the output label. logoIdx is the logo's
// input index.
func logoFilter(b Brand, vin string, logoIdx, w int) ([]string, string) {
	x, y := logoPos(b.Position)
	return []string{
		fmt.Sprintf("[%d:v]scale=%d*%d/100:-2,format=rgba,colorchannelmixer=aa=%.2f[lg]", logoIdx, w, b.SizePct, b.Opacity),
		fmt.Sprintf("%s[lg]overlay=%s:%s:shortest=1,format=yuv420p[vbr]", vin, x, y),
	}, "[vbr]"
}

// brandSegment encodes an intro or outro once into the shared cache, in the
// exact format of the main video (size, fps, codec, 44.1 kHz stereo AAC), so
// it can be joined by stream copy. The cache file name carries its key.
func (st *Store) brandSegment(kind, file string, b Brand, w, h int, pf perfSpec, enc encoder) (string, float64, error) {
	src := filepath.Join(st.brandDir(), file)
	image := isImageFile(src)
	secs := b.ImageSecs
	silent := image
	if !image {
		d, err := ffx.ProbeDuration(src)
		if err != nil || d <= 0 {
			return "", 0, fmt.Errorf("%s: cannot read its length", kind)
		}
		secs = d
		silent = audioStreams(src) == 0
	}
	key := hashKey("seg1", kind, fileSig(src), fmt.Sprintf("%.3f", secs), w, h, pf.fps, pf.crf, pf.preset, enc.name)
	dir := filepath.Join(st.dir, "cache")
	out := filepath.Join(dir, "seg_"+kind+"_"+key+".mp4")
	if fi, err := os.Stat(out); err == nil && fi.Size() > 0 {
		return out, secs, nil
	}
	build := func(e encoder) []string {
		args := append([]string{"-y"}, e.pre...)
		if image {
			args = append(args, "-loop", "1", "-t", fmt.Sprintf("%.3f", secs), "-i", src)
		} else {
			args = append(args, "-i", src)
		}
		vf := fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,fps=%d,setsar=1,format=yuv420p", w, h, w, h, pf.fps)
		if e.tail != "" {
			vf += "," + e.tail
		}
		amap := "0:a"
		if silent {
			args = append(args, "-f", "lavfi", "-t", fmt.Sprintf("%.3f", secs), "-i", "anullsrc=r=44100:cl=stereo")
			amap = "1:a"
		}
		args = append(args, "-map", "0:v", "-map", amap, "-vf", vf)
		args = append(args, e.args(pf)...)
		args = append(args, "-c:a", "aac", "-b:a", "160k", "-ar", "44100", "-ac", "2",
			"-t", fmt.Sprintf("%.3f", secs), "-movflags", "+faststart", out+".tmp.mp4")
		return args
	}
	tmp := out + ".tmp.mp4"
	err := ffx.Run("ffmpeg", build(enc)...)
	if err != nil && enc.hw {
		st.hwFailed()
		err = ffx.Run("ffmpeg", build(softEncoder())...)
	}
	if err != nil {
		os.Remove(tmp)
		return "", 0, err
	}
	// one live segment per kind: drop the older ones
	if old, _ := filepath.Glob(filepath.Join(dir, "seg_"+kind+"_*.mp4")); len(old) > 0 {
		for _, f := range old {
			if f != tmp && f != out {
				os.Remove(f)
			}
		}
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", 0, err
	}
	return out, secs, nil
}

// concatCopy joins parts into out without re-encoding.
func concatCopy(dir string, parts []string, out string) error {
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString("file '" + strings.ReplaceAll(p, "'", `'\''`) + "'\n")
	}
	list := filepath.Join(dir, "concat.txt")
	if err := os.WriteFile(list, []byte(sb.String()), 0o644); err != nil {
		return err
	}
	defer os.Remove(list)
	return ffx.Run("ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", list,
		"-c", "copy", "-movflags", "+faststart", out)
}

// joinBranding puts the cached intro and outro around the finished main
// video by stream copy and writes the result to outPath. It returns the intro
// length (0 when none). When the copy fails it falls back to the old full
// re-encode, honouring the profile and the encoder.
func (st *Store) joinBranding(p *Project, b Brand, mainPath, outPath string, w, h int, pf perfSpec, enc encoder) (float64, error) {
	var parts []string
	var total, intro float64
	if b.Intro != "" {
		seg, d, err := st.brandSegment("intro", b.Intro, b, w, h, pf, enc)
		if err != nil {
			return 0, err
		}
		parts, total, intro = append(parts, seg), total+d, d
	}
	parts = append(parts, mainPath)
	md, err := ffx.ProbeDuration(mainPath)
	if err != nil {
		return 0, err
	}
	total += md
	if b.Outro != "" {
		seg, d, err := st.brandSegment("outro", b.Outro, b, w, h, pf, enc)
		if err != nil {
			return 0, err
		}
		parts, total = append(parts, seg), total+d
	}
	tmp := outPath + ".tmp.mp4"
	err = concatCopy(p.dir, parts, tmp)
	if err == nil {
		if d, derr := ffx.ProbeDuration(tmp); derr != nil || d < total-0.5 || d > total+0.5 {
			err = fmt.Errorf("joined video is %.1fs, expected %.1fs", d, total)
		}
	}
	if err != nil {
		st.update(p, func() { p.addLog("fast join failed (%v), re-encoding the branding pass", err) })
		os.Remove(tmp)
		bb := b
		bb.Logo = "" // the logo is already in the main video
		args, d := brandArgs(st.brandDir(), bb, mainPath, tmp, w, h, pf.fps, softEncoder().args(pf))
		if rerr := ffx.Run("ffmpeg", args...); rerr != nil {
			os.Remove(tmp)
			return 0, rerr
		}
		intro = d
	}
	if err := os.Rename(tmp, outPath); err != nil {
		return 0, err
	}
	return intro, nil
}
