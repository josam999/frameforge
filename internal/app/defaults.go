package app

// defaultGeminiModel is a current Flash model (Google renames and retires these often,
// so gemini.go also tries a list of fallbacks).
// The old default (gemini-2.0-flash) was retired and returns 404.
const defaultGeminiModel = "gemini-3.5-flash"

// retiredGeminiModels are saved values that no longer exist; they are
// replaced by the default so old settings files keep working.
var retiredGeminiModels = map[string]bool{
	"gemini-2.0-flash":      true,
	"gemini-2.0-flash-lite": true,
	"gemini-1.5-flash":      true,
	"gemini-1.5-pro":        true,
	"gemini-pro":            true,
}

// defaultElevenVoice is George, a premade voice that works on the free
// ElevenLabs plan through the API (library voices such as Rachel need a
// paid plan).
const defaultElevenVoice = "JBFqnCBsd6RMkjVDRZzb"
