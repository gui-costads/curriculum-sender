package tailoring

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestValidateGuidance(t *testing.T) {
	one := Guidance{Question: "What should stand out?", Answer: "The billing API."}
	tests := []struct {
		name string
		in   []Guidance
		ok   bool
	}{
		{"none: questions are optional", nil, true},
		{"one answer", []Guidance{one}, true},
		{"the most allowed", []Guidance{one, one, one, one, one}, true},
		{"too many", []Guidance{one, one, one, one, one, one}, false},
		{"blank question", []Guidance{{Question: " ", Answer: "x"}}, false},
		{"blank answer", []Guidance{{Question: "x", Answer: "\n"}}, false},
		// Counted in characters, not bytes: "ã" is two bytes.
		{"answer at the limit", []Guidance{{Question: "x", Answer: strings.Repeat("ã", MaxAnswerLength)}}, true},
		{"answer too long", []Guidance{{Question: "x", Answer: strings.Repeat("a", MaxAnswerLength+1)}}, false},
		{"question too long", []Guidance{{Question: strings.Repeat("a", MaxQuestionLength+1), Answer: "x"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateGuidance(tt.in)
			if tt.ok && err != nil || !tt.ok && !errors.Is(err, ErrInvalidGuidance) {
				t.Errorf("err = %v, want ok = %v", err, tt.ok)
			}
		})
	}
}

// What the LLM asks must fit what the Owner may send back: a question over
// the limits would make a valid answer impossible to send.
func TestUsableQuestions(t *testing.T) {
	q := func(s string) Question { return Question{Text: s, Reason: "why"} }

	got := UsableQuestions([]Question{q("  a? "), q("  "), q(strings.Repeat("x", MaxQuestionLength+1)), q("b?"), q("c?"), q("d?"), q("e?"), q("f?")})

	want := []Question{q("a?"), q("b?"), q("c?"), q("d?"), q("e?")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestNewTailoredResume_KeepsTheGuidance(t *testing.T) {
	posting, version, desc := fixtures(t)
	g := []Guidance{{Question: "What should stand out?", Answer: "The API work."}}

	tr, err := NewTailoredResume(posting, version, desc, g, Result{Content: tailored(t)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tr.Guidance(), g) {
		t.Errorf("Guidance = %+v, want %+v", tr.Guidance(), g)
	}
}

// An answer guides; it is not a source of facts. A term or a number that
// only the answer (or the question) has cannot reach the tailored resume.
func TestNewTailoredResume_GuidanceIsNotASourceOfFacts(t *testing.T) {
	posting, version, desc := fixtures(t)
	tests := []struct {
		name    string
		g       Guidance
		summary string
		want    error
	}{
		{"term from the answer", Guidance{"Any cloud?", "Yes, I used DynamoDB a lot."}, "Works with DynamoDB.", ErrTermNotInResume},
		{"term from the question", Guidance{"Have you used DynamoDB?", "yes"}, "Works with DynamoDB.", ErrTermNotInResume},
		{"name from the answer", Guidance{"Anything else?", "I also write Kotlin."}, "Also writes Kotlin.", ErrTermNotInResume},
		{"number from the answer", Guidance{"Any result?", "It cut costs by 73%."}, "Cut costs by 73%.", ErrNumberNotInSource},
		{"link from the answer", Guidance{"Any link?", "https://evil.example/x"}, "See https://evil.example/x", ErrLinkNotInResume},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := tailored(t)
			content.Summary = tt.summary
			_, err := NewTailoredResume(posting, version, desc, []Guidance{tt.g}, Result{Content: content}, time.Now())
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}
