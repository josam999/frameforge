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

// Render cuts one clip and burns its captions onto a 1080x1920 canvas.
func (r Renderer) Render(ctx context.Context, src string, c Clip, assPath, out string) error {
	filter := fmt.Sprintf(
		"crop=ih*9/16:ih,scale=1080:1920:flags=lanczos,unsharp=3:3:0.7:3:3:0.0,subtitles=%s:fontsdir=%s",
		escapeFilterPath(assPath), escapeFilterPath(r.FontsDir))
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
