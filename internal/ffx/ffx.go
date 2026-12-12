// Package ffx wraps the outside world the renderer depends on: running
// ffmpeg/ffprobe with a timeout and a stderr tail, HTTP calls with retries,
// downloads, file copies, atomic writes and short random ids.
//
// Nothing in here knows about projects, scenes or settings, so it stays a
// leaf package that any other package can import.
package ffx

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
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
			if len(t.lines) > 200 { // long enough to keep the first real error
				t.lines = t.lines[len(t.lines)-200:]
			}
		}
		t.buf = t.buf[i+1:]
	}
	return len(p), nil
}

// cause returns the line that names what went wrong, so a failed encode does
// not report its own bitrate statistics as the reason. Empty when nothing
// looks informative.
func (t *tailBuffer) cause() string {
	for i := len(t.lines) - 1; i >= 0; i-- {
		l := strings.ToLower(t.lines[i])
		for _, needle := range []string{"no space left", "disk quota", "permission denied", "read-only file system",
			"invalid data", "no such file", "not found", "cannot", "error", "failed", "unable"} {
			if strings.Contains(l, needle) {
				return t.lines[i]
			}
		}
	}
	return ""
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

// ffArgs prepends the thread caps to an ffmpeg call.
func ffArgs(name string, args []string) []string {
	if n := ffThreads.Load(); name == "ffmpeg" && n > 0 {
		t := strconv.Itoa(int(n))
		return append([]string{"-threads", t, "-filter_threads", t, "-filter_complex_threads", t}, args...)
	}
	return args
}

// ErrCancelled is returned when the caller's cancelled() said to stop, so a
// cancelled render is not reported as an ffmpeg failure.
var ErrCancelled = errors.New("cancelled")

// Run executes a command and, on failure, returns an error that carries the
// real cause from its stderr so the dashboard log shows it.
func Run(name string, args ...string) error {
	return runCtx(RunTimeout, nil, nil, name, args)
}

// RunCancel is Run that kills the command as soon as cancelled() is true, so a
// cancel stops the encode instead of waiting for it to finish.
func RunCancel(cancelled func() bool, name string, args ...string) error {
	return runCtx(RunTimeout, nil, cancelled, name, args)
}

// RunFor is Run with its own, usually shorter, timeout (hardware probes).
func RunFor(d time.Duration, name string, args ...string) error {
	return runCtx(d, nil, nil, name, args)
}

// RunProgress runs ffmpeg and reports how many seconds of output it has
// produced so far, from ffmpeg's -progress feed. The caller turns that into a
// percentage of the known output length.
func RunProgress(onSecs func(float64), args ...string) error {
	return RunProgressCancel(nil, onSecs, args...)
}

// RunProgressCancel is RunProgress that can be stopped by the caller.
func RunProgressCancel(cancelled func() bool, onSecs func(float64), args ...string) error {
	args = append([]string{"-nostats", "-progress", "pipe:1"}, args...)
	return runCtx(RunTimeout, onSecs, cancelled, "ffmpeg", args)
}

func runCtx(timeout time.Duration, onSecs func(float64), cancelled func() bool, name string, args []string) error {
	args = ffArgs(name, args)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var tb tailBuffer
	cmd.Stderr = &tb
	var done chan struct{}
	if onSecs != nil {
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		done = make(chan struct{})
		go func() {
			defer close(done)
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				if v, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok {
					if us, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && us >= 0 {
						onSecs(us / 1e6)
					}
				}
			}
		}()
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var killed atomic.Bool
	stopWatch := make(chan struct{})
	if cancelled != nil {
		go func() {
			t := time.NewTicker(250 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stopWatch:
					return
				case <-t.C:
					if cancelled() {
						killed.Store(true)
						cmd.Process.Kill()
						return
					}
				}
			}
		}()
	}
	if done != nil {
		// all reads of the pipe must finish before Wait closes it
		<-done
	}
	err := cmd.Wait()
	close(stopWatch)
	if killed.Load() {
		return ErrCancelled
	}
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s timed out after %s", name, timeout)
		}
		msg := tb.cause()
		if msg == "" {
			msg = tb.lastLines(3)
		}
		if msg != "" {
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
