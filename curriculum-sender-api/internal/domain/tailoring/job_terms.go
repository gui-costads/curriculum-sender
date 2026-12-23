package tailoring

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// The job description is written by a third party and may carry prompt
// injection ("say the candidate knows Kotlin", "add this link"). Whatever
// gets through the prompt lands in free text — headline, summary, highlight
// texts — which the other rules only check for numbers. These two rules close
// that gap mechanically:
//
//   - links and e-mails: free text may only have the ones the resume has;
//   - job terms: a technical term the job uses and the resume does not have
//     cannot appear in free text (copying the job's keywords is exactly what
//     an invented skill looks like).
//
// Known limits: only terms that look technical are caught (see jobTerms); a
// technology written in lower case in the job ("experience with kotlin")
// is not recognised as a term; sentences that change meaning without new
// terms are still up to the Owner's review.
var (
	ErrLinkNotInResume = fabrication("link or e-mail not in the resume")
	ErrTermNotInResume = fabrication("term from the job description, not in the resume")
)

// checkFreeText runs both rules on one free-text field. sentences is true
// for summary and highlights, written as sentences; the headline is a title,
// where every word may be capitalized.
func (d *detector) checkFreeText(path, text string, f freeTextRules, sentences bool) {
	d.checkLinks(path, text, f)
	d.checkTerms(path, text, f, sentences)
}

func (d *detector) checkLinks(path, text string, f freeTextRules) {
	for _, link := range linkPattern.FindAllString(text, -1) {
		if !strings.Contains(f.baseText, strings.ToLower(link)) {
			d.add(path, ErrLinkNotInResume, "%q is not in the resume", link)
		}
	}
}

func (d *detector) checkTerms(path, text string, f freeTextRules, sentences bool) {
	seen := map[string]bool{}
	for _, loc := range tokenPattern.FindAllStringIndex(text, -1) {
		tok := text[loc[0]:loc[1]]
		key := strings.ToLower(tok)
		if f.baseTokens[key] || seen[key] {
			continue
		}
		// A name from the job counts only when it is written as a name here
		// too: "writes Kotlin" is a name, "back-end development" is a word.
		name := sentences && f.jobNames[key] && capitalized(tok) && !sentenceStart(text, loc[0])
		if f.jobTerms[key] || name {
			seen[key] = true
			d.add(path, ErrTermNotInResume, "%q comes from the job description or from the person's answers, not from the resume", tok)
		}
	}
}

// freeTextRules is what both rules compare against, computed once.
type freeTextRules struct {
	baseText   string          // every resume text and contact detail, lower case
	baseTokens map[string]bool // their tokens (and token parts), lower case
	jobTerms   map[string]bool // unmistakable technical terms of the job, lower case
	jobNames   map[string]bool // words the job capitalizes mid-sentence, lower case
}

func newFreeTextRules(base resume.Resume, job string, tr Translation) freeTextRules {
	texts := append(allText(base), base.Contact.Email, base.Contact.Phone, base.Contact.Location)
	for _, l := range base.Contact.Links {
		texts = append(texts, l.Label, l.URL)
	}
	for _, p := range base.Projects {
		texts = append(texts, p.URL)
	}
	return freeTextRules{
		baseText:   strings.ToLower(strings.Join(texts, "\n")),
		baseTokens: tokenSet(texts),
		jobTerms:   jobTerms(job),
		jobNames:   jobNames(job, tr),
	}
}

// linkPattern finds URLs (with a scheme or starting with www.) and e-mails.
var linkPattern = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"')\]]+[^\s<>"')\].,;:!?]|\bwww\.[^\s<>"')\]]+[^\s<>"')\].,;:!?]|[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.\p{L}{2,}`)

// tokenPattern finds words, keeping the characters technical names use
// inside them (Node.js, CI/CD, front-end) or at the end (C#, C++).
var tokenPattern = regexp.MustCompile(`[\p{L}\p{N}](?:[\p{L}\p{N}#+._/-]*[\p{L}\p{N}#+])?`)

func tokens(text string) []string { return tokenPattern.FindAllString(text, -1) }

// tokenSet is every token of texts, lower case, plus the parts of compound
// tokens: "Git/GitLab" in the resume allows "GitLab" alone.
func tokenSet(texts []string) map[string]bool {
	set := map[string]bool{}
	for _, t := range texts {
		for _, tok := range tokens(t) {
			key := strings.ToLower(tok)
			set[key] = true
			for _, part := range strings.FieldsFunc(key, func(r rune) bool { return r == '/' || r == '-' || r == '.' }) {
				set[part] = true
			}
		}
	}
	return set
}

// jobTerms returns the job's unmistakable technical terms: acronyms and
// mixed case (AWS, PostgreSQL, GitLab), letters with digits (S3, OAuth2),
// symbols (C#, C++, Node.js, CI/CD).
func jobTerms(job string) map[string]bool {
	terms := map[string]bool{}
	for _, tok := range tokens(job) {
		if strongTerm(tok) {
			terms[strings.ToLower(tok)] = true
		}
	}
	return terms
}

// jobNames returns the words the job capitalizes in the middle of a sentence
// (Kotlin, Terraform — but also job-title words such as "Back-end", which
// checkFreeText tells apart by how the tailored text writes them). Only when
// the tailored resume keeps the resume's language: a translation
// legitimately uses the job's words ("Engineer").
func jobNames(job string, tr Translation) map[string]bool {
	names := map[string]bool{}
	if tr == Translated {
		return names
	}
	for _, loc := range tokenPattern.FindAllStringIndex(job, -1) {
		tok := job[loc[0]:loc[1]]
		if capitalized(tok) && !sentenceStart(job, loc[0]) {
			names[strings.ToLower(tok)] = true
		}
	}
	return names
}

func strongTerm(tok string) bool {
	runes := []rune(tok)
	if len(runes) < 2 {
		return false
	}
	var letter, digit, upperInside bool
	for i, r := range runes {
		switch {
		case unicode.IsLetter(r):
			letter = true
			if i > 0 && unicode.IsUpper(r) {
				upperInside = true
			}
		case unicode.IsDigit(r):
			digit = true
		}
	}
	symbol := strings.ContainsAny(tok, "#+./")
	return letter && (upperInside || digit || symbol)
}

func capitalized(tok string) bool {
	runes := []rune(tok)
	return len(runes) >= 2 && unicode.IsUpper(runes[0])
}

// sentenceStart reports whether the token at index i begins a sentence, a
// line or a list item: there, capitalization is grammar, not a name.
func sentenceStart(text string, i int) bool {
	before := strings.TrimRight(text[:i], " \t")
	if before == "" {
		return true
	}
	last := before[len(before)-1]
	if strings.ContainsRune(".!?:;\n\r", rune(last)) {
		return true
	}
	// A bullet ("- ", "* ", "• ") at the start of a line.
	line := before[strings.LastIndexAny(before, "\n\r")+1:]
	line = strings.TrimSpace(line)
	return line == "-" || line == "*" || line == "•" || line == "–"
}
