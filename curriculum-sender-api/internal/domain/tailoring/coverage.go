package tailoring

import (
	"sort"
	"strings"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// Coverage is how a TailoredResume answers the terms of its job, computed
// in Go from texts that are already stored: no LLM, nothing saved. Its
// point is the gaps: what the job asks for that the base resume does not
// have, which the Owner may add to the base — only if it is true; the
// tailoring itself can never add it.
//
// Terms are found the same way rule 7 (job terms) finds them, so there is a
// single idea of "a term of the job". Each list keeps the job's spelling,
// and the terms the job repeats most come first.
type Coverage struct {
	Used    []string // in the tailored resume
	Unused  []string // in the base resume, left out of the tailored one
	Missing []string // unmistakable technical terms (AWS, C#) the base does not have
	// Other words the job capitalizes mid-sentence that the base does not
	// have: often a technology (Kotlin), sometimes the company, a city or a
	// title word. The Owner tells them apart.
	Unsure []string
}

// NewCoverage sorts the job's terms by where they appear, leaving out the
// ones the Owner chose to ignore.
func NewCoverage(job string, base resume.Resume, tailored Content, ignored IgnoredTerms) Coverage {
	inTailored := tokenSet(contentText(tailored))
	inBase := tokenSet(allText(base))

	var c Coverage
	for _, t := range termsOf(job) {
		if ignored.has(t.key) {
			continue
		}
		switch {
		case has(inTailored, t.key):
			c.Used = append(c.Used, t.spelling)
		case has(inBase, t.key):
			c.Unused = append(c.Unused, t.spelling)
		case t.strong:
			c.Missing = append(c.Missing, t.spelling)
		default:
			c.Unsure = append(c.Unsure, t.spelling)
		}
	}
	return c
}

// has reports whether a job term is in a set of resume tokens. A compound
// term ("Spring/Spring Boot" gives "Spring/Spring") is there when each of
// its parts is.
func has(set map[string]bool, key string) bool {
	if set[key] {
		return true
	}
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '/' })
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if !set[p] {
			return false
		}
	}
	return true
}

type jobTerm struct {
	key      string // lower case
	spelling string // as the job first writes it
	strong   bool   // unmistakable technical term, not just a capitalized word
	count    int
	first    int // position of the first occurrence, to break ties
}

// termsOf lists the job's terms (jobTerms' strong terms and jobNames'
// capitalized words), most repeated first.
func termsOf(job string) []jobTerm {
	strong := jobTerms(job)
	names := jobNames(job, SameLanguage)
	byKey := map[string]*jobTerm{}
	var order []*jobTerm
	for i, tok := range tokens(job) {
		key := strings.ToLower(tok)
		if !strong[key] && !names[key] {
			continue
		}
		t, ok := byKey[key]
		if !ok {
			t = &jobTerm{key: key, spelling: tok, strong: strong[key], first: i}
			byKey[key] = t
			order = append(order, t)
		}
		t.count++
	}
	// Counted over every occurrence, even those at the start of a sentence;
	// a word becomes a term by appearing as one at least once.
	sort.SliceStable(order, func(i, j int) bool { return order[i].count > order[j].count })
	terms := make([]jobTerm, len(order))
	for i, t := range order {
		terms[i] = *t
	}
	return terms
}

// contentText is every text of a TailoredResume that a term can appear in.
func contentText(c Content) []string {
	texts := []string{c.Name, c.Headline, c.Summary}
	texts = append(texts, c.Skills...)
	for _, e := range c.Experiences {
		texts = append(texts, e.Company, e.Role)
		for _, h := range e.Highlights {
			texts = append(texts, h.Text)
		}
	}
	for _, p := range c.Projects {
		texts = append(texts, p.Name)
		for _, h := range p.Highlights {
			texts = append(texts, h.Text)
		}
	}
	for _, e := range c.Education {
		texts = append(texts, e.Institution, e.Degree)
	}
	for _, cert := range c.Certifications {
		texts = append(texts, cert.Name, cert.Issuer)
	}
	return texts
}
