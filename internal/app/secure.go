package app

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// secure wraps the whole server with three browser-side protections. The
// dashboard has no password, so a web page open in the user's browser must not
// be able to drive it:
//   - Host check: only IP addresses, "localhost", single-label names and
//     .local/.lan names are served. A page on attacker.example that rebinds its
//     DNS name to 127.0.0.1 is refused (DNS rebinding).
//   - Cross-site writes: POST/PUT/DELETE are refused when the browser says the
//     request comes from another site (Sec-Fetch-Site) or its Origin host is not
//     this server's Host (CSRF). Tools such as curl send neither header and keep
//     working.
//   - Headers that stop framing and content sniffing.
func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostAllowed(r.Host) {
			http.Error(w, "unexpected Host header", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if crossSite(r) {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func crossSite(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return true
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return true
		}
	}
	return false
}

// hostAllowed reports whether a Host header names this machine in a way a
// remote web page cannot fake: an IP literal, localhost, a name with no dots
// (a LAN hostname) or a .local / .lan name.
func hostAllowed(host string) bool {
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(strings.ToLower(h), "[]")
	if h == "" {
		return false
	}
	if net.ParseIP(h) != nil || h == "localhost" {
		return true
	}
	if !strings.Contains(h, ".") {
		return true
	}
	return strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".localhost")
}
