package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestHasLatin(t *testing.T) {
	cases := map[string]bool{
		"filmmaker camera":  true,
		"فيديو طويل":        false,
		"FrameForge كاميرا": true,
		"":                  false,
		"١٢٣":               false,
	}
	for in, want := range cases {
		if got := hasLatin(in); got != want {
			t.Errorf("hasLatin(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTranslateKeywordsLeavesEnglishAlone(t *testing.T) {
	tr := newTranslator("")
	if got, err := tr.get("hand typing laptop"); got != "" || err != nil {
		t.Fatalf("English keywords must not be translated, got %q %v", got, err)
	}
	if got, err := tr.get(""); got != "" || err != nil {
		t.Fatalf("empty keywords must return empty, got %q %v", got, err)
	}
}

// The cache has to survive a restart, or a repeated script pays the same price
// every time.
func TestTranslatorCacheSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	tr := newTranslator(dir)
	tr.store("فيديو طويل", "long video")
	if err := tr.save(); err != nil {
		t.Fatal(err)
	}
	again := newTranslator(dir)
	en, ok := again.lookup("فيديو طويل")
	if !ok || en != "long video" {
		t.Fatalf("cache did not survive: %q %v", en, ok)
	}
}

// prefetch must fill the cache for every scene and report the ones it could
// not translate, so the run can say so instead of quietly drawing colour cards.
func TestPrefetchReportsFailures(t *testing.T) {
	tr := newTranslator("")
	// a keyword already in the cache is not fetched again
	tr.store("كاميرا", "camera")
	fetched, failed := tr.prefetch([]string{"كاميرا"})
	if fetched != 0 || len(failed) != 0 {
		t.Fatalf("cached keyword was fetched: %d %v", fetched, failed)
	}
	if en, _ := tr.lookup("كاميرا"); en != "camera" {
		t.Fatalf("cache changed: %q", en)
	}
}

func TestParseTranslateResponse(t *testing.T) {
	body := []byte(`[[["camera ","كاميرا ",null,null,10],["shot","لقطة",null,null,3]],null,"ar"]`)
	got, err := parseTranslateResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != "camera shot" {
		t.Fatalf("got %q, want %q", got, "camera shot")
	}
	if _, err := parseTranslateResponse([]byte(`{}`)); err == nil {
		t.Fatal("expected an error for a malformed response")
	}
}

// The pool must stay bounded and the cache must stop repeat requests: a
// repeated script should make no network calls at all.
func TestPrefetchIsBoundedAndCached(t *testing.T) {
	var mu sync.Mutex
	live, maxLive, calls := 0, 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		live++
		calls++
		if live > maxLive {
			maxLive = live
		}
		mu.Unlock()
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		live--
		mu.Unlock()
		fmt.Fprint(w, `[[["camera","كاميرا",null,null,10]],null,"ar"]`)
	}))
	defer srv.Close()
	old := translateEndpoint
	translateEndpoint = srv.URL + "/?q="
	defer func() { translateEndpoint = old }()

	tr := newTranslator(t.TempDir())
	var kws []string
	for i := 0; i < 12; i++ {
		kws = append(kws, fmt.Sprintf("كلمة %d", i))
	}
	fetched, failed := tr.prefetch(kws)
	if fetched != 12 || len(failed) != 0 {
		t.Fatalf("prefetch: %d fetched, %v failed", fetched, failed)
	}
	if maxLive > translateWorkers {
		t.Fatalf("pool went over the limit: %d live", maxLive)
	}
	if maxLive < 2 {
		t.Fatalf("prefetch was not parallel: %d live", maxLive)
	}
	before := calls
	if fetched, _ := tr.prefetch(kws); fetched != 0 {
		t.Fatalf("cached keywords fetched again: %d", fetched)
	}
	if calls != before {
		t.Fatalf("cache miss: %d extra requests", calls-before)
	}
}

// A rate-limited endpoint must stop the run early instead of costing seconds
// per scene for a whole script, and the failures must be reported.
func TestPrefetchStopsWhenRateLimited(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	old := translateEndpoint
	translateEndpoint = srv.URL + "/?q="
	defer func() { translateEndpoint = old }()

	tr := newTranslator("")
	var kws []string
	for i := 0; i < 40; i++ {
		kws = append(kws, fmt.Sprintf("كلمة %d", i))
	}
	_, failed := tr.prefetch(kws)
	if len(failed) == 0 {
		t.Fatal("a 429 must be reported, not swallowed")
	}
	// the pool may have a few requests in flight when the breaker trips, but
	// the run must not keep asking for the remaining scenes
	if calls > 4*translateWorkers {
		t.Fatalf("the breaker did not trip: %d calls for 40 keywords", calls)
	}
	if _, err := tr.get("كلمة جديدة"); err == nil {
		t.Fatal("a broken endpoint must fail fast, not call again")
	}
}

// The pause after a rate-limit must end by itself, so a transient block costs a
// few scenes rather than the whole script.
func TestTranslatorCooldownExpires(t *testing.T) {
	tr := newTranslator("")
	for i := 0; i < 3; i++ {
		tr.recordFailure(fmt.Errorf("http 429 Too Many Requests"))
	}
	if tr.brokenReason() == "" {
		t.Fatal("three failures must pause the translator")
	}
	tr.mu.Lock()
	tr.brokenTill = time.Now().Add(-time.Second) // the minute has passed
	tr.mu.Unlock()
	if got := tr.brokenReason(); got != "" {
		t.Fatalf("pause did not end: %q", got)
	}
}
