package app

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Google Trends (daily trending searches) with category classification and
// filters. The RSS feed is public and needs no key.

var trendGeos = map[string]string{
	"EG": "Egypt", "SA": "Saudi Arabia", "AE": "UAE", "US": "United States",
	"GB": "United Kingdom", "FR": "France", "DE": "Germany", "IN": "India",
}

// trendCategories classifies a topic with English and Arabic keywords.
var trendCategories = map[string][]string{
	"economy":       {"economy", "inflation", "bank", "interest rate", "tax", "market", "trade", "اقتصاد", "تضخم", "بنك", "ضريبة", "أسعار", "سوق"},
	"investing":     {"stock", "invest", "crypto", "bitcoin", "shares", "etf", "earnings", "استثمار", "أسهم", "بورصة", "عملة رقمية", "بيتكوين"},
	"technology":    {"ai", "app", "tech", "iphone", "android", "chip", "software", "robot", "google", "apple", "openai", "gemini", "تكنولوجيا", "ذكاء اصطناعي", "تطبيق"},
	"art":           {"art", "film", "movie", "music", "album", "museum", "concert", "فن", "فيلم", "موسيقى", "متحف", "حفلة"},
	"entertainment": {"season", "episode", "celebrity", "show", "trailer", "netflix", "series", "game", "مسلسل", "حلقة", "مشاهير", "لعبة"},
	"sports":        {"match", "league", "cup", "goal", "football", "nba", "olympics", "مباراة", "دوري", "كأس", "هدف", "كرة"},
	"science":       {"nasa", "space", "study", "research", "discovery", "planet", "climate", "علم", "فضاء", "دراسة", "اكتشاف", "كوكب"},
	"health":        {"health", "doctor", "disease", "diet", "fitness", "mental", "sleep", "صحة", "طبيب", "مرض", "نوم"},
	"lifestyle":     {"recipe", "travel", "fashion", "home", "beauty", "food", "cooking", "وصفة", "سفر", "موضة", "طبخ", "جمال"},
}

// trendSensitive hides topics that need care unless the user asks for them.
var trendSensitive = []string{
	"death", "dead", "dies", "killed", "shooting", "murder", "attack", "war", "crash",
	"suicide", "terror", "explosion", "rape", "abuse", "hostage",
	"وفاة", "قتل", "هجوم", "حرب", "انتحار", "انفجار",
}

type trendTopic struct {
	Title        string   `json:"title"`
	NewsTitle    string   `json:"news_title"`
	NewsURL      string   `json:"news_url"`
	TrafficLabel string   `json:"traffic_label"`
	Traffic      int      `json:"traffic"`
	Categories   []string `json:"categories"`
	Sensitive    bool     `json:"sensitive"`
}

type trendFeed struct {
	Items []struct {
		Title   string `xml:"title"`
		PubDate string `xml:"pubDate"`
		Traffic string `xml:"approx_traffic"`
		News    []struct {
			Title string `xml:"news_item_title"`
			URL   string `xml:"news_item_url"`
		} `xml:"news_item"`
	} `xml:"channel>item"`
}

// parseTraffic turns "200K+" into 200000, "1M+" into 1000000.
func parseTraffic(label string) int {
	t := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(label), ",", ""), "+", ""))
	m := regexp.MustCompile(`^(\d+(?:\.\d+)?)([KM]?)$`).FindStringSubmatch(t)
	if m == nil {
		return 0
	}
	v, _ := strconv.ParseFloat(m[1], 64)
	switch m[2] {
	case "K":
		v *= 1_000
	case "M":
		v *= 1_000_000
	}
	return int(v)
}

// matchWhole reports whether any word appears in the text. ASCII words must
// match as whole words ("ai" must not match inside "Entertainment"); Arabic
// words match as substrings because Arabic word boundaries differ.
func matchWhole(text string, words []string) []string {
	low := strings.ToLower(text)
	var found []string
	for _, w := range words {
		wl := strings.ToLower(w)
		if wl == "" {
			continue
		}
		ascii := true
		for _, r := range wl {
			if r > 127 {
				ascii = false
				break
			}
		}
		if !ascii {
			if strings.Contains(low, wl) {
				found = append(found, w)
			}
			continue
		}
		if regexp.MustCompile(`(^|[^a-z0-9])` + regexp.QuoteMeta(wl) + `([^a-z0-9]|$)`).MatchString(low) {
			found = append(found, w)
		}
	}
	return found
}

func classifyTrend(title, newsTitle string) []string {
	text := title + " " + newsTitle
	var out []string
	for name, words := range trendCategories {
		if len(matchWhole(text, words)) > 0 {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return []string{"general"}
	}
	sort.Strings(out)
	return out
}

func isSensitiveTrend(title, newsTitle string) bool {
	return len(matchWhole(title+" "+newsTitle, trendSensitive)) > 0
}

// parseTrends reads the RSS body into classified topics. A changed feed
// format raises a clear error instead of returning wrong topics.
func parseTrends(body []byte) ([]trendTopic, error) {
	var f trendFeed
	if err := xml.Unmarshal(body, &f); err != nil {
		return nil, fmt.Errorf("Google Trends feed could not be read: %v", err)
	}
	if len(f.Items) == 0 {
		return nil, fmt.Errorf("Google Trends feed has no topics; the format may have changed")
	}
	var out []trendTopic
	for _, it := range f.Items {
		title := strings.TrimSpace(it.Title)
		if title == "" {
			continue
		}
		t := trendTopic{Title: title, TrafficLabel: strings.TrimSpace(it.Traffic)}
		if len(it.News) > 0 {
			t.NewsTitle = strings.TrimSpace(it.News[0].Title)
			t.NewsURL = strings.TrimSpace(it.News[0].URL)
		}
		t.Traffic = parseTraffic(t.TrafficLabel)
		t.Categories = classifyTrend(t.Title, t.NewsTitle)
		t.Sensitive = isSensitiveTrend(t.Title, t.NewsTitle)
		out = append(out, t)
	}
	return out, nil
}

// fetchTrends downloads and classifies the feed for a country.
func fetchTrends(geo string) ([]trendTopic, error) {
	if _, ok := trendGeos[geo]; !ok {
		return nil, fmt.Errorf("unsupported country: %s", geo)
	}
	req, err := http.NewRequest("GET", "https://trends.google.com/trending/rss?geo="+geo, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (FrameForge)")
	resp, err := safeClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach Google Trends: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Trends returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return parseTrends(body)
}

// registerTrendsRoutes serves the trending topics. Filters: cat (one
// category, empty = all), min (minimum traffic), sensitive=1 to include
// topics that need care.
func registerTrendsRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("GET /api/trends", func(w http.ResponseWriter, r *http.Request) {
		geo := r.URL.Query().Get("geo")
		if geo == "" {
			geo = "EG"
		}
		topics, err := fetchTrends(geo)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		cat := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("cat")))
		minTraf := parseTraffic(r.URL.Query().Get("min"))
		withSensitive := r.URL.Query().Get("sensitive") == "1"
		out := topics[:0]
		for _, t := range topics {
			if t.Sensitive && !withSensitive {
				continue
			}
			if t.Traffic < minTraf {
				continue
			}
			if cat != "" && cat != "all" {
				found := false
				for _, c := range t.Categories {
					if c == cat {
						found = true
					}
				}
				if !found {
					continue
				}
			}
			out = append(out, t)
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Traffic > out[j].Traffic })
		writeJSON(w, map[string]interface{}{"geo": geo, "topics": out})
	})
}
