package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func send(h http.Handler, method, host string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/watch/config", strings.NewReader(`{"dir":"","enabled":false}`))
	req.Host = host
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecureWrapper(t *testing.T) {
	_, h := newTestServer(t)
	ok := func(host string, want bool) {
		t.Helper()
		if got := hostAllowed(host); got != want {
			t.Errorf("hostAllowed(%q)=%v want %v", host, got, want)
		}
	}
	for _, g := range []string{"127.0.0.1:8080", "localhost:8080", "[::1]:8080", "192.168.1.5:8080", "mypc:8080", "phone.local", "box.lan:80"} {
		ok(g, true)
	}
	for _, b := range []string{"attacker.example", "evil.com:8080", "a.b.c", ""} {
		ok(b, false)
	}
	if r := send(h, "POST", "attacker.example:8080", nil); r.Code != 403 {
		t.Errorf("rebinding host: %d", r.Code)
	}
	if r := send(h, "POST", "127.0.0.1:8080", map[string]string{"Origin": "http://evil.example"}); r.Code != 403 {
		t.Errorf("cross-origin POST: %d", r.Code)
	}
	if r := send(h, "POST", "127.0.0.1:8080", map[string]string{"Sec-Fetch-Site": "cross-site"}); r.Code != 403 {
		t.Errorf("cross-site fetch: %d", r.Code)
	}
	if r := send(h, "POST", "127.0.0.1:8080", map[string]string{"Origin": "http://127.0.0.1:8080", "Sec-Fetch-Site": "same-origin"}); r.Code != 200 {
		t.Errorf("same-origin POST must work: %d", r.Code)
	}
	r := send(h, "POST", "127.0.0.1:8080", nil)
	if r.Code != 200 {
		t.Errorf("curl-style POST (no Origin) must work: %d", r.Code)
	}
	if r.Header().Get("X-Frame-Options") != "DENY" || r.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("security headers missing: %v", r.Header())
	}
	if r := send(h, "GET", "attacker.example", nil); r.Code != 403 {
		t.Errorf("GET with rebinding host: %d", r.Code)
	}
}
