package app

import (
	"strings"
	"testing"
)

func TestParseTraffic(t *testing.T) {
	cases := map[string]int{"200K+": 200000, "1M+": 1000000, "5K": 5000, "2,000+": 2000, "500": 500, "junk": 0, "": 0}
	for in, want := range cases {
		if got := parseTraffic(in); got != want {
			t.Errorf("parseTraffic(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMatchWholeAscii(t *testing.T) {
	if len(matchWhole("Entertainment tonight", []string{"ai"})) != 0 {
		t.Fatal(`"ai" must not match inside "Entertainment"`)
	}
	if len(matchWhole("new ai tool", []string{"ai"})) != 1 {
		t.Fatal(`"ai" must match as a whole word`)
	}
}

func TestMatchWholeArabicSubstring(t *testing.T) {
	if len(matchWhole("أسعار البنزين ارتفعت", []string{"أسعار"})) != 1 {
		t.Fatal("Arabic words match as substrings")
	}
}

func TestClassifyTrend(t *testing.T) {
	if got := classifyTrend("البنك المركزي يرفع أسعار الفايدة", "")[0]; got != "economy" {
		t.Fatalf("Arabic economy topic classified as %v", got)
	}
	got := classifyTrend("big football match tonight", "")
	if len(got) != 1 || got[0] != "sports" {
		t.Fatalf("football topic classified as %v", got)
	}
	if got := classifyTrend("random words here", ""); len(got) != 1 || got[0] != "general" {
		t.Fatalf("unmatched topic must be general, got %v", got)
	}
}

func TestParseTrendsFixture(t *testing.T) {
	body := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
<item>
  <title>مباراة الأهلي والزمالك</title>
  <pubDate>Thu, 03 Dec 2026 07:00:00 -0800</pubDate>
  <ht:approx_traffic xmlns:ht="http://www.google.com/trends/hottrends">200K+</ht:approx_traffic>
  <ht:news_item xmlns:ht="http://www.google.com/trends/hottrends">
    <ht:news_item_title>نتيجة مباراة القمة</ht:news_item_title>
    <ht:news_item_url>https://example.com/1</ht:news_item_url>
  </ht:news_item>
</item>
<item>
  <title>celebrity death hoax</title>
  <ht:approx_traffic xmlns:ht="http://www.google.com/trends/hottrends">1M+</ht:approx_traffic>
</item>
</channel></rss>`
	topics, err := parseTrends([]byte(body))
	if err != nil {
		t.Fatalf("fixture must parse: %v", err)
	}
	if len(topics) != 2 {
		t.Fatalf("want 2 topics, got %d", len(topics))
	}
	t0 := topics[0]
	if t0.Traffic != 200000 || t0.TrafficLabel != "200K+" {
		t.Fatalf("traffic parsed wrong: %+v", t0)
	}
	if t0.NewsTitle == "" || t0.NewsURL != "https://example.com/1" {
		t.Fatalf("news fields missing: %+v", t0)
	}
	if t0.Sensitive {
		t.Fatal("a football match is not sensitive")
	}
	if !topics[1].Sensitive {
		t.Fatal("a death topic must be flagged sensitive")
	}
}

func TestParseTrendsFormatChanged(t *testing.T) {
	if _, err := parseTrends([]byte(`<html><body>not a feed</body></html>`)); err == nil {
		t.Fatal("a changed feed format must raise a clear error, not wrong topics")
	}
	if _, err := parseTrends([]byte(`garbage`)); err == nil {
		t.Fatal("invalid XML must error")
	}
	if err := func() error { _, e := parseTrends([]byte(`garbage`)); return e }(); err != nil && !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("error should explain the feed could not be read: %v", err)
	}
}

func TestSensitiveFilter(t *testing.T) {
	if !isSensitiveTrend("وفاة فنان مشهور", "") {
		t.Fatal("Arabic death keyword must be sensitive")
	}
	if isSensitiveTrend("مباراة كرة قدم", "") {
		t.Fatal("an ordinary match is not sensitive")
	}
}
