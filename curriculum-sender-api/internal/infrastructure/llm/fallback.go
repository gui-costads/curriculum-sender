package llm

// Models that accept the server-side fallback ("fallbacks": "default"). The
// API rejects the field on the others (Claude Haiku 5.5 has no server-side
// fallback), so it is sent only to these. A model not listed — an older one,
// or one released after this list — gets no fallback: the request still
// works, and a refusal becomes tailoring.ErrTailorFailed as usual.
var fallbackModels = map[string]bool{
	"claude-opus-5-5":   true,
	"claude-opus-5":     true,
	"claude-sonnet-5-5": true,
	"claude-fable-5-2":  true,
	"claude-fable-5-1":  true,
	"claude-mythos-5-2": true,
	"claude-mythos-5-1": true,
}

func serverFallback(model string) bool { return fallbackModels[model] }
