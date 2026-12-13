package app

import (
	"encoding/binary"
	"errors"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
)

const maxFontBytes = 20 << 20

var fontExts = map[string]bool{".ttf": true, ".otf": true}

func (st *Store) fontsDir() string { return filepath.Join(st.dir, "fonts") }

// Recommended Arabic fonts (SIL Open Font License, from the Google Fonts repo).
var recommendedFonts = map[string]struct{ File, URL, Label string }{
	"tajawal": {"Tajawal-Bold.ttf", "https://raw.githubusercontent.com/google/fonts/main/ofl/tajawal/Tajawal-Bold.ttf", "Tajawal (عصري، واضح)"},
	"amiri":   {"Amiri-Bold.ttf", "https://raw.githubusercontent.com/google/fonts/main/ofl/amiri/Amiri-Bold.ttf", "Amiri (نسخ كلاسيكي)"},
	"almarai": {"Almarai-Bold.ttf", "https://raw.githubusercontent.com/google/fonts/main/ofl/almarai/Almarai-Bold.ttf", "Almarai (عربي بسيط)"},
	"anton":   {"Anton-Regular.ttf", "https://raw.githubusercontent.com/google/fonts/main/ofl/anton/Anton-Regular.ttf", "Anton (إنجليزي عريض)"},
	"bebas":   {"BebasNeue-Regular.ttf", "https://raw.githubusercontent.com/google/fonts/main/ofl/bebasneue/BebasNeue-Regular.ttf", "Bebas Neue (إنجليزي)"},
}

// fontFamily reads the family name from a TrueType/OpenType name table.
func fontFamily(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(b) < 12 {
		return "", errors.New("not a font file")
	}
	n := int(binary.BigEndian.Uint16(b[4:6]))
	for i := 0; i < n; i++ {
		rec := 12 + i*16
		if rec+16 > len(b) {
			break
		}
		if string(b[rec:rec+4]) != "name" {
			continue
		}
		off := int(binary.BigEndian.Uint32(b[rec+8 : rec+12]))
		if off+6 > len(b) {
			break
		}
		count := int(binary.BigEndian.Uint16(b[off+2 : off+4]))
		strOff := off + int(binary.BigEndian.Uint16(b[off+4:off+6]))
		best := ""
		for k := 0; k < count; k++ {
			r := off + 6 + k*12
			if r+12 > len(b) {
				break
			}
			plat := binary.BigEndian.Uint16(b[r : r+2])
			id := binary.BigEndian.Uint16(b[r+6 : r+8])
			ln := int(binary.BigEndian.Uint16(b[r+8 : r+10]))
			so := strOff + int(binary.BigEndian.Uint16(b[r+10:r+12]))
			if (id != 1 && id != 16) || so+ln > len(b) {
				continue
			}
			var s string
			if plat == 3 || plat == 0 {
				u := make([]uint16, ln/2)
				for j := range u {
					u[j] = binary.BigEndian.Uint16(b[so+2*j:])
				}
				s = string(utf16.Decode(u))
			} else if plat == 1 {
				s = string(b[so : so+ln])
			}
			s = strings.TrimSpace(s)
			if s != "" && (best == "" || id == 1 && plat == 3) {
				best = s
			}
		}
		if best != "" {
			return best, nil
		}
	}
	return "", errors.New("مش لاقي اسم الخط في الملف: جرّب خط تاني")
}

// FontInfo is an installed font file and its family name.
type FontInfo struct {
	File   string `json:"file"`
	Family string `json:"family"`
}

func (st *Store) listFonts() []FontInfo {
	out := []FontInfo{}
	entries, _ := os.ReadDir(st.fontsDir())
	for _, e := range entries {
		if e.IsDir() || !fontExts[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		fam, err := fontFamily(filepath.Join(st.fontsDir(), e.Name()))
		if err != nil {
			continue
		}
		out = append(out, FontInfo{e.Name(), fam})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

func cleanFontName(name string) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	var sb strings.Builder
	for _, r := range name {
		if r == '.' || r == '-' || r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			sb.WriteRune(r)
		}
	}
	name = strings.TrimLeft(sb.String(), ".")
	if name == "" || !fontExts[strings.ToLower(filepath.Ext(name))] {
		return "", errors.New("use a .ttf or .otf font file")
	}
	return name, nil
}

func (st *Store) saveFont(name string, r io.Reader) (string, error) {
	name, err := cleanFontName(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(st.fontsDir(), 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(st.fontsDir(), ".upload-"+ffx.RandID())
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxFontBytes+1))
	f.Close()
	if err == nil && n > maxFontBytes {
		err = fmt.Errorf("font is larger than %d MB", maxFontBytes>>20)
	}
	if err == nil {
		_, err = fontFamily(tmp) // must parse as a font
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return name, os.Rename(tmp, filepath.Join(st.fontsDir(), name))
}

func (st *Store) deleteFont(name string) error {
	name, err := cleanFontName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(st.fontsDir(), name))
}

// installRecommendedFont downloads one of the whitelisted fonts.
func (st *Store) installRecommendedFont(id string) (string, error) {
	rf, ok := recommendedFonts[id]
	if !ok {
		return "", errors.New("unknown font")
	}
	req, err := http.NewRequest("GET", rf.URL, nil)
	if err != nil {
		return "", err
	}
	resp, err := ffx.HTTPDo(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	return st.saveFont(rf.File, resp.Body)
}

// defaultCaptionFont picks a family for the script's language: an installed
// Arabic-capable font when the text is Arabic, otherwise Noto Sans.
func (st *Store) defaultCaptionFont(arabic bool) (string, bool) {
	fonts := st.listFonts()
	if arabic {
		for _, pref := range []string{"Tajawal", "Amiri"} {
			for _, f := range fonts {
				if strings.EqualFold(f.Family, pref) {
					return f.Family, true
				}
			}
		}
		if len(fonts) > 0 {
			return fonts[0].Family, true
		}
		return "Noto Naskh Arabic", false
	}
	return "Noto Sans", true
}
