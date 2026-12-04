package clips

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Renderer shells out to ffmpeg for audio extraction and clip rendering.
type Renderer struct {
	FFmpeg   string
	FontsDir string
	// Fit keeps the whole frame on the vertical canvas over a blurred copy of itself
	// instead of centre-cropping. Landscape talking-head footage is usually already a
	// close-up, so a centre crop turns it into half a face; Fit is the mode for that.
	Fit bool
}

// NewRenderer returns a renderer with the usual ffmpeg binary and Noto fonts.
func NewRenderer() Renderer {
	return Renderer{FFmpeg: "ffmpeg", FontsDir: "/usr/share/fonts/truetype/noto"}
}

func (r Renderer) run(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, r.FFmpeg, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ExtractAudio writes a 16 kHz mono wav, which is what the ASR sidecar expects.
func (r Renderer) ExtractAudio(ctx context.Context, src, dst string) error {
	return r.run(ctx, "-y", "-v", "error", "-i", src, "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", dst)
}

// ClipFilter is the ffmpeg filter chain that turns one source frame into a captioned
// 1080x1920 frame. Fit pads a full-width frame between blurred bands; otherwise the
// frame is centre-cropped to 9:16.
func ClipFilter(assPath, fontsDir string, fit bool) string {
	subs := fmt.Sprintf("subtitles=%s:fontsdir=%s", escapeFilterPath(assPath), escapeFilterPath(fontsDir))
	if fit {
		return fmt.Sprintf(
			"split=2[bg][fg];"+
				"[bg]scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920,gblur=sigma=24[b];"+
				"[fg]scale=1080:-2:flags=lanczos[f];"+
				"[b][f]overlay=(W-w)/2:(H-h)/2,unsharp=3:3:0.5:3:3:0.0,%s", subs)
	}
	return fmt.Sprintf(
		"crop=ih*9/16:ih,scale=1080:1920:flags=lanczos,unsharp=3:3:0.7:3:3:0.0,%s", subs)
}

// Render cuts one clip and burns its captions onto a 1080x1920 canvas.
func (r Renderer) Render(ctx context.Context, src string, c Clip, assPath, out string) error {
	filter := ClipFilter(assPath, r.FontsDir, r.Fit)
	return r.run(ctx,
		"-y", "-v", "error",
		"-ss", fmt.Sprintf("%.3f", c.Start),
		"-to", fmt.Sprintf("%.3f", c.End),
		"-i", src,
		"-vf", filter,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		out)
}

// escapeFilterPath quotes a path for use inside an ffmpeg filter argument.
func escapeFilterPath(p string) string {
	p = strings.ReplaceAll(p, `\`, `\\`)
	p = strings.ReplaceAll(p, ":", `\:`)
	p = strings.ReplaceAll(p, "'", `\'`)
	return p
}
