package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Script analysis: check how strong the opening is (a viewer decides in the
// first 3 seconds, about 7 spoken words) and split the script into scenes of
// a good length. Gemini rewrites when a key is set, otherwise local rules.

type analysis struct {
	Score  int      `json:"score"`  // opening strength, 0-100
	Hook   string   `json:"hook"`   // suggested first line
	Scenes []string `json:"scenes"` // suggested scene texts, hook first
	Notes  []string `json:"notes"`
	AI     bool     `json:"ai"`
}

const (
	hookMaxWords  = 9  // about 3 seconds of speech
	sceneMinWords = 5  // shorter scenes feel like flicker
	sceneMaxWords = 22 // longer scenes drag
)

func splitSentences(script string) []string {
	var out []string
	cur := strings.Builder{}
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for _, r := range script {
		switch r {
		case '\n':
			flush()
		case '.', '!', '?', '؟', '؛':
			cur.WriteRune(r)
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

func wordCount(s string) int { return len(strings.Fields(s)) }

var greetings = []string{"hello", "hi ", "hi,", "welcome", "today we", "in this video", "مرحبا", "اهلا", "أهلا", "السلام", "النهاردة هنتكلم", "في الفيديو ده", "اهلا بيكم", "أهلا بيكم"}

func hasHookTrait(first string) bool {
	if strings.ContainsAny(first, "?؟") {
		return true
	}
	for _, r := range first {
		if r >= '0' && r <= '9' || r >= '٠' && r <= '٩' {
			return true
		}
	}
	l := strings.ToLower(first)
	for _, w := range []string{"you", "never", "secret", "stop", "why", "how", "what if", "لو", "ليه", "إزاي", "ازاي", "سر", "متعرفش", "لا تعرف", "أنت", "انت", "ممنوع", "أخطر", "اخطر"} {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

func startsWithGreeting(first string) bool {
	l := strings.ToLower(strings.TrimSpace(first))
	for _, g := range greetings {
		if strings.HasPrefix(l, g) {
			return true
		}
	}
	return false
}

// shortenHook keeps the first clause when the opening is too long.
func shortenHook(first string) string {
	if wordCount(first) <= hookMaxWords {
		return first
	}
	for _, sep := range []string{"،", ",", " و", " but ", " and ", " because "} {
		if i := strings.Index(first, sep); i > 0 && wordCount(first[:i]) >= 3 && wordCount(first[:i]) <= hookMaxWords {
			return strings.TrimSpace(first[:i]) + "."
		}
	}
	w := strings.Fields(first)
	return strings.Join(w[:hookMaxWords], " ") + "."
}

// splitLong cuts an over-long sentence near its middle at a comma or conjunction.
func splitLong(s string) []string {
	if wordCount(s) <= sceneMaxWords {
		return []string{s}
	}
	w := strings.Fields(s)
	mid := len(w) / 2
	best := -1
	for d := 0; d < mid-2; d++ {
		for _, i := range []int{mid + d, mid - d} {
			if i < 3 || i >= len(w)-3 {
				continue
			}
			t := w[i-1]
			if strings.HasSuffix(t, ",") || strings.HasSuffix(t, "،") || w[i] == "and" || w[i] == "but" || strings.HasPrefix(w[i], "و") && utf8.RuneCountInString(w[i]) > 2 {
				best = i
				break
			}
		}
		if best >= 0 {
			break
		}
	}
	if best < 0 {
		best = mid
	}
	return append(splitLong(strings.Join(w[:best], " ")), splitLong(strings.Join(w[best:], " "))...)
}

func analyzeLocal(script string) analysis {
	a := analysis{Score: 100}
	sents := splitSentences(script)
	if len(sents) == 0 {
		a.Score = 0
		a.Notes = []string{"السكريبت فاضي"}
		return a
	}
	first := sents[0]
	if wordCount(first) > hookMaxWords {
		a.Score -= 25
		a.Notes = append(a.Notes, "أول جملة طويلة: الهوك لازم يتقال في أول 3 ثواني (حوالي 9 كلمات)")
	}
	if startsWithGreeting(first) {
		a.Score -= 25
		a.Notes = append(a.Notes, "البداية بترحيب: ابدأ بالفكرة القوية بدل التحية")
	}
	if !hasHookTrait(first) {
		a.Score -= 20
		a.Notes = append(a.Notes, "الجملة الأولى مفيهاش سؤال أو رقم أو تشويق: جرّب تبدأ بسؤال أو معلومة صادمة")
	}
	if a.Score < 0 {
		a.Score = 0
	}
	a.Hook = shortenHook(first)

	// scenes: hook alone first, then merge tiny sentences, split long ones
	rest := sents[1:]
	if a.Hook != first {
		rest = append([]string{strings.TrimSpace(strings.TrimPrefix(first, strings.TrimSuffix(a.Hook, ".")))}, rest...)
		rest[0] = strings.TrimLeft(rest[0], " ,،.-")
		if strings.TrimSpace(rest[0]) == "" {
			rest = rest[1:]
		}
	}
	scenes := []string{a.Hook}
	var carry string
	for _, s := range rest {
		for _, part := range splitLong(s) {
			if carry != "" {
				part = carry + " " + part
				carry = ""
			}
			if wordCount(part) < sceneMinWords {
				carry = part
				continue
			}
			scenes = append(scenes, part)
		}
	}
	if carry != "" {
		if len(scenes) > 1 {
			scenes[len(scenes)-1] += " " + carry
		} else {
			scenes = append(scenes, carry)
		}
	}
	a.Scenes = scenes
	if len(scenes) < 4 {
		a.Notes = append(a.Notes, "المشاهد قليلة: 4 مشاهد على الأقل بتخلي الإيقاع أسرع")
	}
	return a
}

func analyzeScript(s Settings, script string) analysis {
	local := analyzeLocal(script)
	if !s.UseGemini || s.GeminiAPIKey == "" || strings.TrimSpace(script) == "" {
		return local
	}
	out, err := geminiText(s, `You are a short-video script editor. Judge the opening and split the script into scenes.
Rules: the first scene is a hook of at most 9 words that grabs attention (question, number, bold claim), no greeting.
Other scenes are one idea each, 6 to 22 words. Keep the language and meaning of the script.
Return only JSON: {"score":0-100,"hook":"...","scenes":["hook","scene 2",...],"notes":["short advice in Arabic"]}
Script:
`+script)
	if err != nil {
		return local
	}
	out = strings.TrimSpace(out)
	out = strings.TrimPrefix(out, "```json")
	out = strings.TrimPrefix(out, "```")
	out = strings.TrimSuffix(out, "```")
	var g analysis
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &g) != nil || len(g.Scenes) == 0 || strings.TrimSpace(g.Hook) == "" {
		return local
	}
	g.AI = true
	if g.Score < 0 || g.Score > 100 {
		g.Score = local.Score
	}
	return g
}

func registerAnalyzeRoutes(mux *http.ServeMux, st *Store) {
	mux.HandleFunc("POST /api/projects/{id}/analyze", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		st.mu.Lock()
		script, s := p.Script, st.Settings
		st.mu.Unlock()
		writeJSON(w, analyzeScript(s, script))
	})
	mux.HandleFunc("POST /api/script/analyze", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Script string `json:"script"`
		}
		if err := decode(r, &in); err != nil || strings.TrimSpace(in.Script) == "" {
			http.Error(w, "اكتب السكريبت", 400)
			return
		}
		st.mu.Lock()
		s := st.Settings
		st.mu.Unlock()
		writeJSON(w, analyzeScript(s, in.Script))
	})
	// apply replaces the scene list (and the script text) with the suggestion
	mux.HandleFunc("POST /api/projects/{id}/analyze/apply", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		var in struct {
			Scenes []string `json:"scenes"`
		}
		if err := decode(r, &in); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		var clean []string
		for _, t := range in.Scenes {
			if t = strings.TrimSpace(t); t != "" {
				clean = append(clean, t)
			}
		}
		if len(clean) == 0 {
			http.Error(w, "مفيش مشاهد: اكتب جملة واحدة على الأقل في السكريبت", 400)
			return
		}
		err := st.editScenes(p, func(old []*Scene) ([]*Scene, error) {
			var ns []*Scene
			for _, t := range clean {
				sc := &Scene{Text: t, Keywords: keywordsOf(t)}
				for _, o := range old { // keep footage of scenes whose text did not change
					if o.Text == t {
						*sc = *o
						break
					}
				}
				ns = append(ns, sc)
			}
			p.Script = strings.Join(clean, "\n")
			return ns, nil
		})
		if err != nil {
			code := 400
			if errors.Is(err, errBusy) {
				code = 409
			}
			http.Error(w, err.Error(), code)
			return
		}
		writeJSON(w, map[string]int{"scenes": len(clean)})
	})
}

func init() { extraRoutes = append(extraRoutes, registerAnalyzeRoutes) }
