package clips

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// The caption style asks for Noto Sans Arabic, and the renderer points ffmpeg at a
// fonts directory that holds it. Leaving that directory to the system fonts broke
// Arabic captions on Windows, where libass found no Arabic glyphs and drew a box
// for every letter: the old default was the Linux path /usr/share/fonts/truetype/noto.

const (
	captionFontFile = "NotoSansArabic.ttf"
	captionFontURL  = "https://raw.githubusercontent.com/google/fonts/main/ofl/notosansarabic/NotoSansArabic%5Bwdth%2Cwght%5D.ttf"
	// CaptionFontFamily is the family name the ASS style asks for.
	CaptionFontFamily = "Noto Sans Arabic"
)

// FontsDir returns a directory that holds an Arabic font for ffmpeg's fontsdir.
// It downloads the font once into the user cache dir; when that fails it falls
// back to the system font directories so a render still runs.
func FontsDir() string {
	if dir := cachedFontDir(); dir != "" {
		return dir
	}
	for _, dir := range systemFontDirs() {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}
	return ""
}

// cachedFontDir downloads the caption font if it is not there yet and returns the
// directory holding it, or "" when the font is unavailable.
func cachedFontDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "clipforge-fonts")
	dest := filepath.Join(dir, captionFontFile)
	if st, err := os.Stat(dest); err == nil && st.Size() > 300000 {
		return dir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	if err := downloadFont(dest); err != nil {
		return ""
	}
	return dir
}

func downloadFont(dest string) error {
	req, err := http.NewRequest("GET", captionFontURL, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("font download: http %s", resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 8<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if n < 300000 {
		os.Remove(tmp)
		return fmt.Errorf("font download: %d bytes is too small", n)
	}
	return os.Rename(tmp, dest)
}

// systemFontDirs are the places an Arabic font may already be installed.
func systemFontDirs() []string {
	switch runtime.GOOS {
	case "windows":
		win := os.Getenv("WINDIR")
		if win == "" {
			win = `C:\Windows`
		}
		return []string{filepath.Join(win, "Fonts")}
	case "darwin":
		return []string{"/System/Library/Fonts", "/Library/Fonts"}
	}
	return []string{"/usr/share/fonts/truetype/noto", "/usr/share/fonts", "/usr/local/share/fonts"}
}
