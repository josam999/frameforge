package clips

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFontsDirIsNeverTheLinuxOnlyPath(t *testing.T) {
	dir := FontsDir()
	if dir == "" {
		t.Skip("no font directory available on this machine")
	}
	if runtime.GOOS != "linux" && dir == "/usr/share/fonts/truetype/noto" {
		t.Fatalf("Linux-only font path used on %s", runtime.GOOS)
	}
	if filepath.Base(dir) == "clipforge-fonts" {
		if st, err := os.Stat(filepath.Join(dir, captionFontFile)); err != nil {
			t.Fatalf("cached font dir has no font: %v", err)
		} else if st.Size() < 300000 {
			t.Fatalf("cached font is only %d bytes", st.Size())
		}
	}
}

func TestSystemFontDirsPerOS(t *testing.T) {
	dirs := systemFontDirs()
	if len(dirs) == 0 {
		t.Fatal("no system font dirs")
	}
	if runtime.GOOS == "windows" {
		for _, d := range dirs {
			if d == "/usr/share/fonts/truetype/noto" {
				t.Fatalf("Windows got a Linux font path: %v", dirs)
			}
		}
	}
}
