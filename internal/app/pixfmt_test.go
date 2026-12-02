package app

import "testing"

// Phones and WhatsApp cannot play yuv444p H.264, so the software encoder must
// always ask for yuv420p.
func TestSoftEncoderForcesYuv420p(t *testing.T) {
	args := softEncoder().build(26, "veryfast")
	ok := false
	for i, a := range args {
		if a == "-pix_fmt" && i+1 < len(args) && args[i+1] == "yuv420p" {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("libx264 args lack -pix_fmt yuv420p: %v", args)
	}
}
