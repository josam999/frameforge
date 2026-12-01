package app

import "net/http"

// Narration languages. A project's Lang picks the TTS language and the
// ElevenLabs voice; it does not change the script text.

type langInfo struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Label string `json:"label"`
}

var languages = []langInfo{
	{"ar", "Arabic", "العربية"}, {"en", "English", "English"}, {"es", "Spanish", "Español"},
	{"fr", "French", "Français"}, {"de", "German", "Deutsch"}, {"tr", "Turkish", "Türkçe"},
	{"pt", "Portuguese", "Português"}, {"it", "Italian", "Italiano"}, {"ru", "Russian", "Русский"},
	{"hi", "Hindi", "हिन्दी"}, {"id", "Indonesian", "Bahasa Indonesia"}, {"ur", "Urdu", "اردو"},
}

func langByCode(code string) (langInfo, bool) {
	for _, l := range languages {
		if l.Code == code {
			return l, true
		}
	}
	return langInfo{}, false
}

// voiceFor picks the ElevenLabs voice for a project's language.
func voiceFor(s Settings, lang string) string {
	if v := s.VoicesByLang[lang]; v != "" && lang != "" {
		return v
	}
	return s.ElevenLabsVoiceID
}

func init() {
	extraRoutes = append(extraRoutes, func(mux *http.ServeMux, st *Store) {
		mux.HandleFunc("GET /api/languages", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, languages)
		})
	})
}
