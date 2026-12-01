package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHTTPDoRetriesServerErrors(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) < 3 {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()
	req, _ := http.NewRequest("POST", srv.URL, strings.NewReader("x"))
	resp, err := httpDo(req)
	if err != nil || resp.StatusCode != 200 || n != 3 {
		t.Fatalf("err=%v status=%v attempts=%d", err, resp, n)
	}
}

func TestTailBuffer(t *testing.T) {
	var tb tailBuffer
	tb.Write([]byte("a\nb\n\nc\nd\n"))
	if got := tb.lastLines(2); got != "c | d" {
		t.Fatalf("got %q", got)
	}
}
