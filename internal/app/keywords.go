package app

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Stock search only works in English: Pixabay and Pexels index their clips with
// English tags, so Arabic scene keywords come back empty and the scene falls back
// to a colour card. Scenes planned by the AI already carry English keywords; this
// covers the no-AI path, where the keywords are cut out of the Arabic line itself.

// hasLatin reports whether s contains a Latin letter, which means the keywords are
// already usable for a stock search.
func hasLatin(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			return true
		}
	}
	return false
}

// translator turns Arabic scene keywords into English search terms, with a
// bounded pool and a cache that survives a restart. A long script makes one
// call per scene, and doing them one at a time was the longest part of a
// render: 90 scenes cost about eight minutes before any audio existed.
type translator struct {
	mu   sync.Mutex
	mem  map[string]string
	path string // cache file, "" keeps it in memory only
	sem  chan struct{}
	fail []string // keywords that could not be translated, with the reason

	// The endpoint is unofficial and rate-limits hard: after a few failures in
	// a row, stop asking for a minute instead of spending five seconds per
	// scene to be told no. The pause ends on its own, so a transient block
	// costs a few scenes rather than the whole script.
	broken     string
	brokenTill time.Time
	consecFail int
}

// translateCooldown is how long the translator stays quiet after the endpoint
// fails three times in a row.
const translateCooldown = time.Minute

const (
	translateWorkers   = 6
	translateCacheFile = "translations.json"
)

func newTranslator(cacheDir string) *translator {
	t := &translator{mem: map[string]string{}, sem: make(chan struct{}, translateWorkers)}
	if cacheDir != "" {
		t.path = filepath.Join(cacheDir, translateCacheFile)
		if b, err := os.ReadFile(t.path); err == nil {
			var m map[string]string
			if json.Unmarshal(b, &m) == nil {
				for k, v := range m {
					if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
						t.mem[k] = v
					}
				}
			}
		}
	}
	return t
}

// lookup returns the cached translation for kw.
func (t *translator) lookup(kw string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	en, ok := t.mem[kw]
	return en, ok
}

func (t *translator) store(kw, en string) {
	t.mu.Lock()
	t.mem[kw] = en
	t.mu.Unlock()
}

// save writes the cache so a repeated script costs nothing the second time.
func (t *translator) save() error {
	if t.path == "" {
		return nil
	}
	t.mu.Lock()
	m := make(map[string]string, len(t.mem))
	for k, v := range t.mem {
		m[k] = v
	}
	t.mu.Unlock()
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return ffx.WriteFileAtomic(t.path, b, 0o644)
}

// get returns the English terms for one keyword, using the cache and then the
// network. It is safe to call from several goroutines: the pool is bounded.
func (t *translator) get(kw string) (string, error) {
	kw = strings.TrimSpace(kw)
	if kw == "" || hasLatin(kw) {
		return "", nil
	}
	if en, ok := t.lookup(kw); ok {
		return en, nil
	}
	if msg := t.brokenReason(); msg != "" {
		return "", fmt.Errorf("%s", msg)
	}
	t.sem <- struct{}{}
	en, err := googleTranslate(kw)
	<-t.sem
	if err != nil || en == "" {
		if err == nil {
			err = fmt.Errorf("empty translation")
		}
		t.recordFailure(err)
		return "", err
	}
	t.recordSuccess()
	t.store(kw, en)
	return en, nil
}

// brokenReason returns why the endpoint stopped answering, if it is paused.
func (t *translator) brokenReason() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.broken == "" || time.Now().After(t.brokenTill) {
		return ""
	}
	return t.broken
}

func (t *translator) recordSuccess() {
	t.mu.Lock()
	t.consecFail = 0
	t.mu.Unlock()
}

// recordFailure trips the breaker after three failures in a row, so a
// rate-limited endpoint does not cost a few seconds per scene for a whole
// script.
func (t *translator) recordFailure(err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.consecFail++
	if t.consecFail >= 3 {
		t.broken = err.Error()
		t.brokenTill = time.Now().Add(translateCooldown)
		t.consecFail = 0
	}
}

// prefetch translates the keywords of every scene, six at a time, before the
// assets stage starts. It returns how many were fetched and the scenes whose
// keywords could not be translated, so the run can say so out loud instead of
// quietly turning them into colour cards.
func (t *translator) prefetch(keywords []string) (fetched int, failed map[string]string) {
	failed = map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var n int
	work := make(chan string)
	for i := 0; i < translateWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for kw := range work {
				if _, ok := t.lookup(kw); ok {
					continue
				}
				if msg := t.brokenReason(); msg != "" {
					mu.Lock()
					failed[kw] = msg
					mu.Unlock()
					continue
				}
				en, err := t.get(kw)
				mu.Lock()
				if err != nil {
					failed[kw] = err.Error()
				} else if en != "" {
					n++
				}
				mu.Unlock()
			}
		}()
	}
	seen := map[string]bool{}
	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" || hasLatin(kw) || seen[kw] {
			continue
		}
		seen[kw] = true
		work <- kw
	}
	close(work)
	wg.Wait()
	if err := t.save(); err != nil {
		// the cache is an optimisation; a failure to write it is not a run failure
		_ = err
	}
	return n, failed
}

// translateClient is HTTP/1.1 only. Go's HTTP/2 client is refused with 429 by
// translate.googleapis.com for every request while curl over HTTP/2 is served
// normally, so the fix for "Google is rate-limiting us" was the protocol, not a
// pool. Measured: 429 in 260-500 ms over HTTP/2, 200 in 60-80 ms over HTTP/1.1.
var translateClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:   &tls.Config{},
		ForceAttemptHTTP2: false,
		TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
	},
}

// translateEndpoint is a variable so a test can point it at its own server.
var translateEndpoint = "https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=en&dt=t&q="

func googleTranslate(text string) (string, error) {
	u := translateEndpoint + url.QueryEscape(text)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return "", err
	}
	resp, err := translateClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translate http %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return "", err
	}
	return parseTranslateResponse(body)
}

// parseTranslateResponse pulls the translated text out of the array-of-arrays the
// endpoint returns: [[["hello","مرحبا",null,null,10],...],...].
func parseTranslateResponse(body []byte) (string, error) {
	var raw []json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil || len(raw) == 0 {
		return "", fmt.Errorf("unexpected translate response")
	}
	var segments [][]json.RawMessage
	if err := json.Unmarshal(raw[0], &segments); err != nil {
		return "", fmt.Errorf("unexpected translate response")
	}
	var b strings.Builder
	for _, seg := range segments {
		if len(seg) == 0 {
			continue
		}
		var s string
		if json.Unmarshal(seg[0], &s) == nil {
			b.WriteString(s)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "", fmt.Errorf("empty translation")
	}
	return out, nil
}
