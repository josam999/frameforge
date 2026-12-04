package app

import (
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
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

var translateCache sync.Map // keywords -> English

// translateKeywords returns English search terms for kw. It returns "" when the
// keywords are already English or the translation could not be fetched, so the
// caller keeps whatever it had.
func translateKeywords(kw string) string {
	kw = strings.TrimSpace(kw)
	if kw == "" || hasLatin(kw) {
		return ""
	}
	if v, ok := translateCache.Load(kw); ok {
		return v.(string)
	}
	en, err := googleTranslate(kw)
	if err != nil || en == "" {
		return ""
	}
	translateCache.Store(kw, en)
	return en
}

func googleTranslate(text string) (string, error) {
	u := "https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=en&dt=t&q=" + url.QueryEscape(text)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return "", err
	}
	resp, err := ffx.HTTPDo(req)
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
