package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTMLToText(t *testing.T) {
	got := htmlToText(`<html><head><style>p{}</style><script>var x=1;</script></head><body><nav>menu</nav><h1>Title</h1><p>First &amp; second.</p><p>Third</p></body></html>`)
	if strings.Contains(got, "var x") || strings.Contains(got, "menu") || !strings.Contains(got, "First & second.") {
		t.Fatalf("bad text: %q", got)
	}
}

func TestBlockedIP(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.5", "169.254.169.254", "::1", "0.0.0.0"} {
		if !blockedIP(net.ParseIP(s)) {
			t.Errorf("%s must be blocked", s)
		}
	}
	if blockedIP(net.ParseIP("8.8.8.8")) {
		t.Error("public address must be allowed")
	}
}

func TestFetchArticleRejectsLocal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("secret internal page text. ", 30)))
	}))
	defer srv.Close()
	if _, err := fetchArticle(srv.URL); err == nil {
		t.Fatal("loopback address must be refused")
	}
	if _, err := fetchArticle("file:///etc/passwd"); err == nil {
		t.Fatal("file scheme must be refused")
	}
}

func TestCleanScript(t *testing.T) {
	got := cleanScript("```\n1. Hook line\n- second *line*\n\n**Third**\n```")
	if got != "Hook line\nsecond *line\nThird" {
		t.Fatalf("got %q", got)
	}
}

func TestGenerateScriptFallback(t *testing.T) {
	st, h := newTestServer(t)
	_ = st
	r := call(h, "POST", "/api/script", `{"idea":"الفضاء"}`)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "الفضاء") || !strings.Contains(r.Body.String(), `"ai":false`) {
		t.Fatalf("%d %s", r.Code, r.Body.String())
	}
	if r := call(h, "POST", "/api/script", `{}`); r.Code != 400 {
		t.Fatalf("empty request must be 400, got %d", r.Code)
	}
	if r := call(h, "POST", "/api/script", `{"url":"http://127.0.0.1:9/x"}`); r.Code != 400 {
		t.Fatalf("local link must be 400, got %d", r.Code)
	}
}
