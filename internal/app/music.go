package app

import (
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxMusicBytes = 50 << 20

var musicExts = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".ogg": true, ".aac": true, ".flac": true}

func (st *Store) musicDir() string { return filepath.Join(st.dir, "music") }

// cleanMusicName keeps only a safe base name with an audio extension.
func cleanMusicName(name string) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	var sb strings.Builder
	for _, r := range name {
		switch {
		case r == '.' || r == '-' || r == '_' || r == ' ' || r > 127,
			r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		}
	}
	name = strings.TrimLeft(sb.String(), ".")
	if name == "" || !musicExts[strings.ToLower(filepath.Ext(name))] {
		return "", errors.New("استخدم ملف صوت: mp3 أو wav أو m4a أو ogg أو aac أو flac")
	}
	return name, nil
}

func (st *Store) listMusic() []string {
	out := []string{}
	entries, _ := os.ReadDir(st.musicDir())
	for _, e := range entries {
		if !e.IsDir() && musicExts[strings.ToLower(filepath.Ext(e.Name()))] {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func (st *Store) saveMusic(name string, r io.Reader) (string, error) {
	name, err := cleanMusicName(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(st.musicDir(), 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(st.musicDir(), ".upload-"+ffx.RandID())
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxMusicBytes+1))
	f.Close()
	if err == nil && n > maxMusicBytes {
		err = fmt.Errorf("الملف أكبر من %d ميجا: اضغطه أو قصّه الأول وجرب تاني", maxMusicBytes>>20)
	}
	if err == nil && n == 0 {
		err = errors.New("الملف فاضي: اختار ملف فيه محتوى")
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return name, os.Rename(tmp, filepath.Join(st.musicDir(), name))
}

func (st *Store) deleteMusic(name string) error {
	name, err := cleanMusicName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(st.musicDir(), name))
}

// musicFile resolves the background track: an explicit path wins, else the
// chosen library track if it still exists.
func (st *Store) musicFile(s Settings) string {
	if s.MusicPath != "" {
		if _, err := os.Stat(s.MusicPath); err == nil {
			return s.MusicPath
		}
	}
	if s.MusicTrack != "" {
		if name, err := cleanMusicName(s.MusicTrack); err == nil {
			p := filepath.Join(st.musicDir(), name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// duckSpec is a sidechaincompress setting.
type duckSpec struct {
	threshold, ratio, attack, release float64
}

// duckPreset maps a preset name to how hard the music drops under the voice.
func duckPreset(name string) duckSpec {
	switch name {
	case "light":
		return duckSpec{0.04, 3, 30, 400}
	case "strong":
		return duckSpec{0.015, 10, 15, 700}
	default: // medium
		return duckSpec{0.02, 6, 25, 500}
	}
}

func (d duckSpec) filter() string {
	return fmt.Sprintf("sidechaincompress=threshold=%g:ratio=%g:attack=%g:release=%g",
		d.threshold, d.ratio, d.attack, d.release)
}
