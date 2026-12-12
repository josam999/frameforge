package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	tagBlockRe = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|footer|header|form)[^>]*>.*?</(script|style|noscript|svg|nav|footer|header|form)>`)
	tagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	spaceRe    = regexp.MustCompile(`[ \t\r\f\v]+`)
	blankRe    = regexp.MustCompile(`\n\s*\n+`)
)

// htmlToText reduces a page to its readable text.
func htmlToText(page string) string {
	page = tagBlockRe.ReplaceAllString(page, " ")
	page = regexp.MustCompile(`(?i)</(p|div|h[1-6]|li|br|tr)>|<br\s*/?>`).ReplaceAllString(page, "\n")
	page = tagRe.ReplaceAllString(page, " ")
	page = html.UnescapeString(page)
	page = spaceRe.ReplaceAllString(page, " ")
	lines := strings.Split(page, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(blankRe.ReplaceAllString(strings.Join(lines, "\n"), "\n"))
}

// blockedIP is true for addresses a link must never reach: loopback, private
// ranges, link-local and unspecified. This keeps the link feature from being
// used to probe the user's own network.
func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

// safeClient refuses to connect to blocked addresses, including after redirects.
var safeClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ia := range ips {
				if blockedIP(ia.IP) {
					return nil, errors.New("this address is not allowed")
				}
			}
			var d net.Dialer
			return d.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

const maxPageBytes = 400 << 10

// fetchArticle downloads a public web page and returns its text.
func fetchArticle(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("the link must start with http:// or https://")
	}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (FrameForge)")
	resp, err := safeClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not open the link: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the link returned %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes))
	if err != nil {
		return "", err
	}
	text := htmlToText(string(b))
	if len([]rune(text)) < 200 {
		return "", errors.New("الصفحة دي مفيهاش نص كفاية: جرّب لينك مقال تاني")
	}
	r := []rune(text)
	if len(r) > 8000 {
		r = r[:8000]
	}
	return string(r), nil
}

type scriptRequest struct {
	Idea     string `json:"idea"`
	URL      string `json:"url"`
	Language string `json:"language"` // ar | en | "" = same as the input
	Seconds  int    `json:"seconds"`  // target length
}

// geminiText asks Gemini for plain text.
func geminiText(s Settings, prompt string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"contents": []map[string]interface{}{{"parts": []map[string]string{{"text": prompt}}}},
	})
	resp, err := geminiPost(s, body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return "", fmt.Errorf("Gemini: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var gr struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil || len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("Gemini returned no text")
	}
	return strings.TrimSpace(gr.Candidates[0].Content.Parts[0].Text), nil
}

func scriptPrompt(req scriptRequest, source string) string {
	scenes := req.Seconds / 8
	if scenes < 3 {
		scenes = 3
	}
	if scenes > 14 {
		scenes = 14
	}
	lang := "the same language as the input"
	switch req.Language {
	case "ar":
		lang = "Egyptian-friendly Modern Standard Arabic"
	case "en":
		lang = "English"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Write a voice-over script for a short video of about %d seconds, in %s.\n", req.Seconds, lang)
	fmt.Fprintf(&sb, "Rules: exactly %d lines, one scene per line, each line 1-2 short spoken sentences. Start with a strong hook. End with a short call to action. No titles, no numbering, no stage directions, no emojis, no markdown. Output only the lines.\n\n", scenes)
	if req.Idea != "" {
		fmt.Fprintf(&sb, "Idea: %s\n\n", req.Idea)
	}
	if source != "" {
		fmt.Fprintf(&sb, "Base the script only on facts from this article (do not invent facts):\n%s\n", source)
	}
	return sb.String()
}

var listPrefixRe = regexp.MustCompile(`^\s*(?:[-*•]|\d+[.)])\s*`)

// cleanScript turns model output into one scene per line.
func cleanScript(s string) string {
	s = strings.ReplaceAll(s, "```", "")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(listPrefixRe.ReplaceAllString(l, ""))
		l = strings.Trim(l, "*# ")
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// fallbackScript builds a plain script without Gemini: from an article, its
// first sentences; from an idea, a simple outline the user can edit.
func fallbackScript(req scriptRequest, article string) string {
	if article != "" {
		var sentences []string
		for _, f := range regexp.MustCompile(`[^.!?؟\n]+[.!?؟]`).FindAllString(article, -1) {
			f = strings.TrimSpace(f)
			if n := len([]rune(f)); n >= 30 && n <= 220 {
				sentences = append(sentences, f)
			}
			if len(sentences) >= 8 {
				break
			}
		}
		if len(sentences) > 0 {
			return strings.Join(sentences, "\n")
		}
	}
	idea := strings.TrimSpace(req.Idea)
	if req.Language == "en" || (req.Language == "" && !arabicRe.MatchString(idea)) {
		return strings.Join([]string{
			"Did you know this about " + idea + "?",
			"Here is the first thing worth knowing about " + idea + ".",
			"The second point is the one most people miss.",
			"And the third shows why it matters.",
			"Follow for more.",
		}, "\n")
	}
	return strings.Join([]string{
		"هل تعرف ده عن " + idea + "؟",
		"أول حاجة لازم تعرفها عن " + idea + ".",
		"النقطة التانية اللي أغلب الناس بتغفل عنها.",
		"والنقطة التالتة بتوضح ليه الموضوع مهم.",
		"تابعنا عشان تشوف أكتر.",
	}, "\n")
}

// generateScript returns the script and whether Gemini wrote it.
func (st *Store) generateScript(req scriptRequest) (string, bool, error) {
	text, ai, _, err := st.generateScriptWarn(req)
	return text, ai, err
}

// generateScriptWarn also returns why Gemini was not used, if it failed.
func (st *Store) generateScriptWarn(req scriptRequest) (string, bool, string, error) {
	req.Idea = strings.TrimSpace(req.Idea)
	req.URL = strings.TrimSpace(req.URL)
	if req.Idea == "" && req.URL == "" {
		return "", false, "", errors.New("write an idea or paste a link")
	}
	if len([]rune(req.Idea)) > 1000 {
		return "", false, "", errors.New("the idea is too long (1000 characters max)")
	}
	if req.Seconds < 15 || req.Seconds > 180 {
		req.Seconds = 45
	}
	article := ""
	warn := ""
	if req.URL != "" {
		a, err := fetchArticle(req.URL)
		if err != nil {
			return "", false, "", err
		}
		article = a
	}
	st.mu.Lock()
	s := st.Settings
	st.mu.Unlock()
	if openAIConfigured(s) {
		out, err := openAIText(s, scriptPrompt(req, article))
		if err == nil {
			if text := cleanScript(out); text != "" {
				return text, true, "", nil
			}
			warn = "script provider returned an empty script"
		} else {
			warn = err.Error()
		}
		// fall through to Gemini, then to the plain script
	}
	if s.UseGemini && s.GeminiAPIKey != "" {
		out, err := geminiText(s, scriptPrompt(req, article))
		if err == nil {
			if text := cleanScript(out); text != "" {
				return text, true, "", nil
			}
			warn = "Gemini returned an empty script"
		} else {
			warn = err.Error()
		}
		// fall through to the plain script when Gemini fails
	}
	return fallbackScript(req, article), false, warn, nil
}

func registerScriptRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/script", func(w http.ResponseWriter, r *http.Request) {
		var in scriptRequest
		if decode(r, &in) != nil {
			http.Error(w, "الطلب مش مفهوم: حدّث الصفحة وجرب تاني", 400)
			return
		}
		text, ai, warn, err := st.generateScriptWarn(in)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]interface{}{"script": text, "ai": ai, "warning": warn})
	})
}
