// Package ffx wraps the outside world the renderer depends on: running
// ffmpeg/ffprobe with a timeout and a stderr tail, HTTP calls with retries,
// downloads, file copies, atomic writes and short random ids.
//
// Nothing in here knows about projects, scenes or settings, so it stays a
// leaf package that any other package can import.
package ffx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// RunTimeout caps a single ffmpeg/ffprobe call so a stuck process cannot hang
// a render forever.
var RunTimeout = 20 * time.Minute

// ffThreads caps ffmpeg threads (0 = default). Set from the performance profile.
var ffThreads atomic.Int32

// SetThreads caps ffmpeg threads for every later Run call.
func SetThreads(n int) { ffThreads.Store(int32(n)) }

// tailBuffer keeps the last few lines a command wrote to stderr.
type tailBuffer struct {
	lines []string
	buf   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	for {
		i := strings.IndexByte(string(t.buf), '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(string(t.buf[:i]), "\r")
		if strings.TrimSpace(line) != "" {
			t.lines = append(t.lines, line)
			if len(t.lines) > 40 {
				t.lines = t.lines[len(t.lines)-40:]
			}
		}
		t.buf = t.buf[i+1:]
	}
	return len(p), nil
}

func (t *tailBuffer) lastLines(n int) string {
	if len(t.lines) < n {
		n = len(t.lines)
	}
	if n == 0 {
		return ""
	}
	return strings.Join(t.lines[len(t.lines)-n:], " | ")
}

// Run executes a command and, on failure, returns an error that carries the
// last lines of its stderr so the dashboard log shows the real reason.
func Run(name string, args ...string) error {
	if n := ffThreads.Load(); name == "ffmpeg" && n > 0 {
		t := strconv.Itoa(int(n))
		args = append([]string{"-threads", t, "-filter_threads", t, "-filter_complex_threads", t}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), RunTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var tb tailBuffer
	cmd.Stderr = &tb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s timed out after %s", name, RunTimeout)
		}
		if msg := tb.lastLines(3); msg != "" {
			return fmt.Errorf("%s: %w (%s)", name, err, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// RunOut runs a command and returns its stdout.
func RunOut(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return string(out), err
}

// ProbeDuration returns the duration of a media file in seconds.
func ProbeDuration(path string) (float64, error) {
	out, err := exec.Command("ffprobe", "-v", "quiet",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// CheckTools lists the external binaries the renderer needs.
func CheckTools() []string {
	var missing []string
	for _, n := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(n); err != nil {
			missing = append(missing, n)
		}
	}
	return missing
}

// HTTPClient has a 3 minute timeout (enough for a footage download on a phone)
// so a stalled API call cannot hang a render.
var HTTPClient = &http.Client{Timeout: 3 * time.Minute}

// HTTPDo sends the request, retrying network errors, 429 and 5xx up to three
// times with a short backoff.
func HTTPDo(req *http.Request) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 1500 * time.Millisecond)
			if req.GetBody != nil {
				b, err := req.GetBody()
				if err != nil {
					return nil, err
				}
				req.Body = b
			}
		}
		resp, err := HTTPClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("http %s", resp.Status)
			continue
		}
		return resp, nil
	}
	return nil, lastErr
}

// Download fetches link into path.
func Download(link, path string) error {
	dreq, err := http.NewRequest("GET", link, nil)
	if err != nil {
		return err
	}
	resp, err := HTTPDo(dreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// CopyFile copies src to dst.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// WriteFileAtomic writes to a temp file in the same directory and renames it
// over the target, so a crash never leaves a half-written settings or project file.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

// RandID returns a sortable short id: time first, then random hex.
func RandID() string {
	b := make([]byte, 3)
	rand.Read(b)
	return time.Now().Format("060102-150405") + "-" + hex.EncodeToString(b)
}
