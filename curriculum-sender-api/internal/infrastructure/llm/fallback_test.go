package llm

import "testing"

func TestServerFallback(t *testing.T) {
	tests := []struct {
		model string
		want  bool
	}{
		{"claude-opus-5-5", true},
		{"claude-opus-5", true},
		{"claude-sonnet-5-5", true},
		{"claude-fable-5-2", true},
		{"claude-fable-5-1", true},
		// Listed by the docs (server-side fallback, supported models, 2026-12-21).
		{"claude-opus-5-6", true},
		{"claude-sonnet-5-6", true},
		{"claude-fable-5", true},
		{"claude-haiku-5-5", false}, // no server-side fallback: the API would reject the field
		{"claude-sonnet-5", false},
		{"claude-opus-4-8", false},
		{"something-new", false}, // unknown: leave the field out so the request still works
	}
	for _, tt := range tests {
		if got := serverFallback(tt.model); got != tt.want {
			t.Errorf("serverFallback(%q) = %v, want %v", tt.model, got, tt.want)
		}
	}
}
