package tailoring

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// IgnoredTerms is the Owner's list of job terms the coverage should not show
// (the company's name, social networks in a page footer). It only filters
// the coverage: the fabrication check never sees it.
func TestNewIgnoredTerms(t *testing.T) {
	got, err := NewIgnoredTerms([]string{" Linkedin ", "Contoso", "", "linkedin", "Facebook"})
	if err != nil {
		t.Fatal(err)
	}
	// Trimmed, blanks dropped, repeats (any case) kept once, sorted.
	want := []string{"Contoso", "Facebook", "Linkedin"}
	if !reflect.DeepEqual(got.Terms(), want) {
		t.Errorf("Terms() = %v, want %v", got.Terms(), want)
	}
}

func TestNewIgnoredTerms_Limits(t *testing.T) {
	many := make([]string, MaxIgnoredTerms+1)
	for i := range many {
		many[i] = "t" + strings.Repeat("x", i%50) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
	}
	tests := map[string][]string{
		"a term too long": {strings.Repeat("a", MaxIgnoredTermLength+1)},
		"too many terms":  many,
	}
	for name, terms := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := NewIgnoredTerms(terms)
			if !errors.Is(err, ErrInvalidIgnoredTerms) {
				t.Errorf("err = %v, want ErrInvalidIgnoredTerms", err)
			}
		})
	}
}

func TestNewCoverage_LeavesOutIgnoredTerms(t *testing.T) {
	ignored, err := NewIgnoredTerms([]string{"linkedin", "AWS"})
	if err != nil {
		t.Fatal(err)
	}
	job := "Usamos Go e AWS. Siga a empresa no Linkedin e no Facebook."

	got := NewCoverage(job, base(t), Content{Skills: []string{"Go"}}, ignored)

	want := Coverage{Used: []string{"Go"}, Unsure: []string{"Facebook"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NewCoverage = %+v, want %+v", got, want)
	}
}
