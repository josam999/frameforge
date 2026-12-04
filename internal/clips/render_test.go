package clips

import (
	"strings"
	"testing"
)

func TestClipFilterCentreCrop(t *testing.T) {
	f := ClipFilter("/tmp/a.ass", "/usr/share/fonts", false)
	if !strings.Contains(f, "crop=ih*9/16:ih") {
		t.Fatalf("centre crop missing: %s", f)
	}
	if strings.Contains(f, "gblur") {
		t.Fatalf("centre crop should not blur: %s", f)
	}
	if !strings.Contains(f, "subtitles=/tmp/a.ass") {
		t.Fatalf("captions missing: %s", f)
	}
}

func TestClipFilterFit(t *testing.T) {
	f := ClipFilter("/tmp/a.ass", "/usr/share/fonts", true)
	if strings.Contains(f, "crop=ih*9/16:ih") {
		t.Fatalf("fit mode should not centre crop: %s", f)
	}
	for _, want := range []string{"gblur", "overlay=(W-w)/2:(H-h)/2", "scale=1080:1920:force_original_aspect_ratio=increase"} {
		if !strings.Contains(f, want) {
			t.Fatalf("fit mode missing %q: %s", want, f)
		}
	}
	if !strings.Contains(f, "subtitles=/tmp/a.ass") {
		t.Fatalf("captions missing: %s", f)
	}
}
