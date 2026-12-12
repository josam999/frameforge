package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"frameforge/internal/ffx"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

var arabicRe = regexp.MustCompile(`\p{Arabic}`)

// narrateScene produces the narration mp3 for one scene.
// ElevenLabs when a key is set, else Google TTS when the fallback is on,
// else timed silence so the pipeline still completes.
func (st *Store) narrateScene(p *Project, sc *Scene, idx int) (reused bool) {
	s := st.effective(p)
	name := fmt.Sprintf("narr_%03d.mp3", idx)
	out := filepath.Join(p.dir, name)
	sc.narration = name

	// The narration language: the project's choice, else the script itself.
	// Without this an Arabic script gets an English voice, which the free
	// service answers with an empty turn (no audio) instead of an error.
	lang := ttsLang(sc.Text, p.Lang)

	// cache: the same text, voice, provider and language gives the same audio
	provider, voiceKey := "none", ""
	switch {
	case s.ElevenLabsAPIKey != "":
		provider = "elevenlabs"
		voiceKey = voiceFor(s, lang)
		if sc.VoiceID != "" {
			voiceKey = sc.VoiceID
		}
		voiceKey += "|" + resolveModel(s)
	case s.EdgeTTS && edgePaused() && s.FallbackVoice:
		// the free Microsoft voice just failed here: go straight to the
		// fallback instead of failing the same way on every scene and run
		provider = "google"
	case s.EdgeTTS:
		provider = "edge"
		voiceKey = edgeVoiceFor(s, lang)
		if sc.VoiceID != "" && strings.HasSuffix(sc.VoiceID, "Neural") {
			voiceKey = sc.VoiceID
		}
	case s.FallbackVoice:
		provider = "google"
	}
	key := hashKey("narr1", sc.Text, provider, voiceKey, lang)
	if keyMatches(out, key) {
		if d, err := ffx.ProbeDuration(out); err == nil && d > 0.2 {
			st.update(p, func() { sc.Duration = d })
			return true
		}
	}
	os.Remove(keyPath(out)) // the file is about to change

	var err error
	via := ""
	switch {
	case provider == "google":
		err = googleTTSLang(sc.Text, out, lang)
		via = "google"
	case s.ElevenLabsAPIKey != "" && !elevenPaused():
		voice := voiceFor(s, lang)
		if sc.VoiceID != "" {
			voice = sc.VoiceID
		}
		var used string
		used, err = elevenLabsTTSKeys(sc.Text, s.ElevenLabsAPIKey, voice, resolveModel(s), out)
		via = "elevenlabs"
		if err == nil && used != resolveModel(s) {
			st.update(p, func() { p.addLog("scene %d: model %s was refused, used %s", idx+1, resolveModel(s), used) })
			via = "" // not the model the cache key says: do not cache it
		}
		if err != nil {
			if strings.Contains(err.Error(), "402") {
				pauseEleven() // plan limit: stop calling it for every scene
				err = fmt.Errorf("%w (ElevenLabs paused for 10 minutes, using the free voice; pick a premade voice or upgrade the plan)", err)
			}
			st.update(p, func() { p.addLog("scene %d: ElevenLabs failed: %v", idx+1, err) })
			via = ""
			if s.EdgeTTS && !edgePaused() {
				err = st.edgeNarrate(p, sc, idx, s, lang, out)
				via = "edge"
			}
			if err != nil && s.FallbackVoice {
				err = googleTTSLang(sc.Text, out, lang)
				via = "google"
			}
		}
	case s.EdgeTTS:
		err = st.edgeNarrate(p, sc, idx, s, lang, out)
		via = "edge"
		if err != nil {
			st.update(p, func() {
				p.addLog("scene %d: the free Microsoft voice failed (%v), using the Google voice for a while", idx+1, err)
			})
			pauseEdge()
			via = ""
			if s.FallbackVoice {
				err = googleTTSLang(sc.Text, out, lang)
				via = "google"
			}
		}
	case s.FallbackVoice:
		err = googleTTSLang(sc.Text, out, lang)
		via = "google"
	default:
		err = fmt.Errorf("no voice provider configured")
	}
	if err == nil {
		switch via {
		case "elevenlabs":
			st.update(p, func() {
				p.addLog("scene %d: narrated with ElevenLabs model %s", idx+1, resolveModel(s))
				p.use().ElevenChars += len([]rune(sc.Text))
				p.use().ElevenScenes++
			})
		case "edge":
			st.update(p, func() {
				p.addLog("scene %d: narrated with the free Microsoft voice", idx+1)
				p.use().EdgeScenes++
			})
		case "google":
			st.update(p, func() { p.use().LocalTTSScenes++ })
		}
	}

	if err != nil {
		d := estimateDuration(sc.Text)
		st.update(p, func() {
			p.addLog("scene %d: voice failed, using %.1fs silence", idx+1, d)
			sc.Duration = d
			p.voiceFailed++
		})
		if serr := silence(out, d); serr != nil {
			st.update(p, func() { p.addLog("scene %d: could not write the silent track either: %v", idx+1, serr) })
		}
		if provider == "none" { // nothing to retry later, so the silence is cacheable
			writeKey(out, key)
		}
		return false
	}
	d, perr := ffx.ProbeDuration(out)
	if perr != nil {
		d = estimateDuration(sc.Text)
	}
	st.update(p, func() { sc.Duration = d })
	// Cache the audio under the provider that actually made it, so an unchanged
	// scene is reused on the next run even when a fallback voice did the work.
	// The primary provider keeps its own key, so fixing the voice setting
	// re-synthesises instead of silently keeping the fallback audio.
	if via == provider {
		writeKey(out, key)
	} else if via != "" {
		writeKey(out, hashKey("narr1", sc.Text, via, narrVoiceKey(via, s, sc, lang), lang))
	}
	return false
}

// narrVoiceKey is the voice part of the narration cache key for one provider.
func narrVoiceKey(provider string, s Settings, sc *Scene, lang string) string {
	switch provider {
	case "elevenlabs":
		v := voiceFor(s, lang)
		if sc.VoiceID != "" {
			v = sc.VoiceID
		}
		return v + "|" + resolveModel(s)
	case "edge":
		if sc.VoiceID != "" && strings.HasSuffix(sc.VoiceID, "Neural") {
			return sc.VoiceID
		}
		return edgeVoiceFor(s, lang)
	}
	return ""
}

func estimateDuration(text string) float64 {
	d := float64(len(strings.Fields(text))) / 2.5
	if d < 2.5 {
		d = 2.5
	}
	return d
}

func silence(out string, seconds float64) error {
	return ffx.Run("ffmpeg", "-y", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
		"-t", fmt.Sprintf("%.3f", seconds), out)
}

// edgePausedUntil stops the free Microsoft voice for a while after it fails,
// so a re-run goes straight to the fallback (and to the cached audio) instead
// of failing the same way on every scene.
var edgePausedUntil atomic.Int64

func edgePaused() bool { return time.Now().Unix() < edgePausedUntil.Load() }

func pauseEdge() { edgePausedUntil.Store(time.Now().Add(5 * time.Minute).Unix()) }

// elevenLabsTTSKeys tries each configured key in order (several keys can be
// separated by commas or new lines). A key that is refused or out of quota
// hands over to the next one, so one exhausted free key does not silence the
// video.
func elevenLabsTTSKeys(text, rawKeys, voiceID, model, out string) (string, error) {
	keys := keyPool(rawKeys)
	if len(keys) == 0 {
		return model, fmt.Errorf("no ElevenLabs API key")
	}
	var last error
	for _, key := range keys {
		m, err := elevenLabsTTS(text, key, voiceID, model, out)
		if err == nil {
			return m, nil
		}
		last = err
	}
	return model, last
}

// elevenLabsTTS posts the text to ElevenLabs (multilingual model handles
// Arabic) and saves the mp3.
// If the chosen model is refused (400/404/422) it retries once with
// eleven_multilingual_v2 and returns the model that was really used.
func elevenLabsTTS(text, key, voiceID, model, out string) (string, error) {
	if model == "" {
		model = fallbackElevenModel
	}
	err := elevenLabsTTSOnce(text, key, voiceID, model, out)
	if err != nil && model != fallbackElevenModel &&
		(strings.Contains(err.Error(), " 400 ") || strings.Contains(err.Error(), " 404 ") || strings.Contains(err.Error(), " 422 ")) {
		if err2 := elevenLabsTTSOnce(text, key, voiceID, fallbackElevenModel, out); err2 == nil {
			return fallbackElevenModel, nil
		}
	}
	return model, err
}

func elevenLabsTTSOnce(text, key, voiceID, model, out string) error {
	if voiceID == "" {
		voiceID = defaultElevenVoice
	}
	body, _ := json.Marshal(map[string]interface{}{
		"text":     text,
		"model_id": model,
	})
	req, err := http.NewRequest("POST",
		elBase+"/text-to-speech/"+voiceID, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("xi-api-key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := ffx.HTTPDo(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("elevenlabs: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// googleTTS is the free fallback: translate TTS in <=200 char chunks,
// stitched through ffmpeg.
func googleTTS(text, out string) error { return googleTTSLang(text, out, "") }

// googleTTSLang speaks in lang ("" = detect Arabic, else English).
func googleTTSLang(text, out, lang string) error {
	if lang == "" {
		lang = "en"
		if arabicRe.MatchString(text) {
			lang = "ar"
		}
	}
	chunks := chunkText(text, 180)
	var parts []string
	for ci, c := range chunks {
		u := "https://translate.google.com/translate_tts?ie=UTF-8&client=tw-ob&tl=" +
			lang + "&q=" + url.QueryEscape(c)
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := ffx.HTTPDo(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("google tts: %s", resp.Status)
		}
		part, err := filepath.Abs(fmt.Sprintf("%s.part%d.mp3", out, ci))
		if err != nil {
			return err
		}
		if err := os.WriteFile(part, body, 0o644); err != nil {
			return err
		}
		parts = append(parts, part)
	}
	defer func() {
		for _, p := range parts {
			os.Remove(p)
		}
	}()
	if len(parts) == 1 {
		return ffx.Run("ffmpeg", "-y", "-i", parts[0], "-ar", "44100", out)
	}
	list, err := filepath.Abs(out + ".list")
	if err != nil {
		return err
	}
	var sb strings.Builder
	for _, p := range parts {
		sb.WriteString("file '" + p + "'\n")
	}
	if err := os.WriteFile(list, []byte(sb.String()), 0o644); err != nil {
		return err
	}
	defer os.Remove(list)
	return ffx.Run("ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", list, "-ar", "44100", out)
}

// chunkText splits at sentence punctuation into <=max-rune chunks,
// hard-splitting long sentences at word boundaries.
func chunkText(text string, max int) []string {
	sents := strings.FieldsFunc(text, func(r rune) bool {
		return strings.ContainsRune(".!؟?؛;\n", r)
	})
	var chunks []string
	cur := ""
	flush := func() {
		if strings.TrimSpace(cur) != "" {
			chunks = append(chunks, strings.TrimSpace(cur))
		}
		cur = ""
	}
	for _, s := range sents {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		for len([]rune(s)) > max {
			words := strings.Fields(s)
			part := ""
			i := 0
			for i < len(words) && len([]rune(part))+len([]rune(words[i]))+1 <= max {
				if part != "" {
					part += " "
				}
				part += words[i]
				i++
			}
			if part != "" {
				flush()
				chunks = append(chunks, part)
			}
			s = strings.Join(words[i:], " ")
		}
		if cur != "" && len([]rune(cur))+2+len([]rune(s)) > max {
			flush()
		}
		if cur != "" {
			cur += ". "
		}
		cur += s
	}
	flush()
	if len(chunks) == 0 {
		chunks = []string{text}
	}
	return chunks
}

// elevenPausedUntil is a unix time. After a 402 (plan does not allow the
// voice) every later scene would fail the same way, so ElevenLabs is skipped
// for a while and the free voice is used straight away.
var elevenPausedUntil atomic.Int64

func elevenPaused() bool { return time.Now().Unix() < elevenPausedUntil.Load() }

func pauseEleven() { elevenPausedUntil.Store(time.Now().Add(10 * time.Minute).Unix()) }
