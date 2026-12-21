package llm

// Models that accept the server-side fallback ("fallbacks": "default"), as
// listed by the docs on 2026-12-21. The API rejects the field on the others
// (Claude Haiku 5.5 has no server-side fallback), so it is sent only to
// these. A model not listed — an older one,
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
	"claude-fable-5":    true,
	// Later than Claude 5.5: their structured outputs follow the schema's
	// property order (see schema.go) and can stop with
	// schema_enforcement_failed (see ask). They never fall back on a
	// general_harms or reasoning_extraction refusal.
	"claude-opus-5-6":   true,
	"claude-sonnet-5-6": true,
}

func serverFallback(model string) bool { return fallbackModels[model] }
