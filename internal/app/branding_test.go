package app

import (
	"frameforge/internal/ffx"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShiftSRT(t *testing.T) {
	in := "1\n00:00:01,500 --> 00:00:03,000\nhi\n"
	got := shiftSRT(in, 2.25)
	if !strings.Contains(got, "00:00:03,750 --> 00:00:05,250") {
		t.Fatal(got)
	}
}

func TestBrandNormalize(t *testing.T) {
	b := Brand{Position: "zz", SizePct: 99, Opacity: 7, ImageSecs: 0}
	b.normalize()
	if b.Position != "br" || b.SizePct != 14 || b.Opacity != 0.85 || b.ImageSecs != 2.5 {
		t.Fatalf("%+v", b)
	}
}

func TestBrandingRender(t *testing.T) {
	st, h := newTestServer(t)
	dir := t.TempDir()
	mk := func(name string, args ...string) string {
		p := filepath.Join(dir, name)
		if err := ffx.Run("ffmpeg", append(append([]string{"-y"}, args...), p)...); err != nil {
			t.Skip("ffmpeg unavailable: ", err)
		}
		return p
	}
	mainV := mk("main.mp4", "-f", "lavfi", "-i", "color=c=blue:s=360x640:d=4:r=20", "-f", "lavfi", "-i", "sine=frequency=440:d=4", "-shortest", "-pix_fmt", "yuv420p")
	logo := mk("logo.png", "-f", "lavfi", "-i", "color=c=red:s=100x100:d=1", "-frames:v", "1")
	intro := mk("intro.mp4", "-f", "lavfi", "-i", "color=c=green:s=640x360:d=2:r=25", "-pix_fmt", "yuv420p") // no audio, other size
	outro := mk("outro.png", "-f", "lavfi", "-i", "color=c=yellow:s=200x200:d=1", "-frames:v", "1")

	body := func(p string) *os.File { f, _ := os.Open(p); return f }
	for kind, p := range map[string]string{"logo": logo, "intro": intro, "outro": outro} {
		f := body(p)
		req := newReq("POST", "/api/brand/upload?kind="+kind+"&name="+filepath.Base(p), f)
		rec := serve(h, req)
		f.Close()
		if rec.Code != 200 {
			t.Fatalf("upload %s: %d %s", kind, rec.Code, rec.Body.String())
		}
	}
	if r := call(h, "POST", "/api/brand/upload?kind=logo&name=x.exe", "zzz"); r.Code != 400 {
		t.Fatal("bad extension must be 400")
	}
	if r := call(h, "POST", "/api/brand/upload?kind=logo&name=x.png", "not an image"); r.Code != 400 {
		t.Fatalf("fake image must be 400, got %d", r.Code)
	}
	b := st.loadBrand()
	if !b.active() || b.Logo == "" || b.Intro == "" || b.Outro == "" {
		t.Fatalf("%+v", b)
	}
	args, introDur := brandArgs(st.brandDir(), b, mainV, filepath.Join(dir, "out.mp4"), 360, 640, 20, softEncoder().args(perfSpec{crf: 26, preset: "ultrafast"}))
	if err := ffx.Run("ffmpeg", args...); err != nil {
		t.Fatal(err)
	}
	if math.Abs(introDur-2) > 0.2 {
		t.Fatalf("intro %v", introDur)
	}
	d, err := ffx.ProbeDuration(filepath.Join(dir, "out.mp4"))
	want := 4 + 2 + b.ImageSecs
	if err != nil || math.Abs(d-want) > 0.6 {
		t.Fatalf("duration %v want %v (%v)", d, want, err)
	}
	if got := audioStreams(filepath.Join(dir, "out.mp4")); got != 1 {
		t.Fatalf("audio streams %d", got)
	}
	if r := call(h, "DELETE", "/api/brand/intro", ""); r.Code != 200 || st.loadBrand().Intro != "" {
		t.Fatal("delete intro")
	}
}

func newReq(method, path string, body *os.File) *http.Request {
	r := httptest.NewRequest(method, path, body)
	r.Host = "127.0.0.1:8080"
	return r
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
