package tailoring

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
)

// Limits that keep the list a list: it is typed by the Owner, one term at a
// time, and read on every job detail.
const (
	MaxIgnoredTerms      = 200
	MaxIgnoredTermLength = 100
)

var (
	ErrInvalidIgnoredTerms = errors.New("invalid ignored terms")
	errTooManyTerms        = domainerr.New(ErrInvalidIgnoredTerms, fmt.Sprintf("at most %d ignored terms", MaxIgnoredTerms))
	errTermTooLong         = domainerr.New(ErrInvalidIgnoredTerms, fmt.Sprintf("an ignored term has at most %d characters", MaxIgnoredTermLength))
)

// IgnoredTerms are job terms the Owner asked the coverage not to show: words
// that are not technologies (the company, a city, the social networks in a
// page footer). They only filter the coverage; the fabrication check (rule 7)
// never sees them, so ignoring a term cannot let it into a tailored resume.
// The zero value is an empty list.
type IgnoredTerms struct {
	terms []string        // as the Owner wrote them, sorted
	keys  map[string]bool // lower case, for matching
}

// NewIgnoredTerms trims each term, drops blanks and repeats (in any case)
// and sorts the rest.
func NewIgnoredTerms(raw []string) (IgnoredTerms, error) {
	t := IgnoredTerms{keys: map[string]bool{}}
	for _, r := range raw {
		term := strings.TrimSpace(r)
		key := strings.ToLower(term)
		if term == "" || t.keys[key] {
			continue
		}
		if utf8.RuneCountInString(term) > MaxIgnoredTermLength {
			return IgnoredTerms{}, errTermTooLong
		}
		t.keys[key] = true
		t.terms = append(t.terms, term)
	}
	if len(t.terms) > MaxIgnoredTerms {
		return IgnoredTerms{}, errTooManyTerms
	}
	sort.Slice(t.terms, func(i, j int) bool {
		return strings.ToLower(t.terms[i]) < strings.ToLower(t.terms[j])
	})
	return t, nil
}

// Terms returns a copy, so the list cannot be changed from outside.
func (t IgnoredTerms) Terms() []string { return append([]string(nil), t.terms...) }

func (t IgnoredTerms) has(key string) bool { return t.keys[key] }

// IgnoredTermsRepository stores the single list of the installation.
type IgnoredTermsRepository interface {
	// Get returns the list; empty when the Owner never saved one.
	Get(ctx context.Context) (IgnoredTerms, error)
	// Save replaces the whole list.
	Save(ctx context.Context, t IgnoredTerms) error
}
