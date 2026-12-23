package tailoring

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// In the chat the Owner may tell a fact the Resume lacks ("I use Claude Code
// to program"). The LLM only proposes how to write it down; the Owner
// reviews, edits and confirms, and only then a new ResumeVersion is born.
// So the ResumeVersion stays the single source of facts, and
// DetectFabrication needs no exception.

// MaxSuggestions is how many one answer may bring: few enough to read each.
const MaxSuggestions = 10

// Proposal is what the LLM answered, not reviewed yet.
type Proposal struct {
	Skills     []string
	Highlights []ProposedHighlight
}

type ProposedHighlight struct {
	Experience int // index in the ResumeVersion the chat is about
	Text       string
}

// Suggestion is one addition offered to the Owner: a skill when Experience
// is nil, otherwise a highlight of that experience.
type Suggestion struct {
	Text       string
	Experience *resume.ExperienceRef
	// Unstated are the names, numbers and technical terms of Text found
	// neither in the Owner's own messages nor in the resume: the LLM (or a
	// job text trying to inject something) brought them in. They are shown,
	// not refused, because "yes" to a question of the LLM is a legitimate
	// way to state a fact, and the Owner has the last word.
	Unstated []string
}

// ReviewProposal turns a Proposal into Suggestions: drops what could not be
// added (blank, too long, repeated, unknown experience) and marks what the
// Owner did not say. Same limits as the term check: a lower case technology
// or a claim without names or numbers is not marked in a highlight.
func ReviewProposal(base resume.Resume, msgs []ChatMessage, p Proposal) []Suggestion {
	said := allText(base)
	for _, m := range msgs {
		if m.Role == RoleOwner { // what the LLM wrote is not the Owner's word
			said = append(said, m.Text)
		}
	}
	stated, numbers := tokenSet(said), numbersIn(said...)

	var out []Suggestion
	skills := base.Skills
	for _, s := range p.Skills {
		s = strings.TrimSpace(s)
		if s == "" || utf8.RuneCountInString(s) > resume.MaxAddedSkill || resume.ContainsText(skills, s) {
			continue
		}
		skills = append(skills[:len(skills):len(skills)], s) // never write into base's array
		// A skill is a name as a whole: every word of it counts.
		out = append(out, Suggestion{Text: s, Unstated: unstated(s, stated, numbers, true)})
	}
	for _, h := range p.Highlights {
		text := strings.TrimSpace(h.Text)
		if h.Experience < 0 || h.Experience >= len(base.Experiences) ||
			text == "" || utf8.RuneCountInString(text) > resume.MaxAddedHighlight {
			continue
		}
		e := base.Experiences[h.Experience]
		if resume.ContainsText(e.Highlights, text) {
			continue
		}
		ref := e.Ref()
		out = append(out, Suggestion{Text: text, Experience: &ref, Unstated: unstated(text, stated, numbers, false)})
	}
	return out[:min(len(out), MaxSuggestions)]
}

// unstated lists the tokens of text that are neither in stated nor, for
// numbers, in numbers. Unless everyWord, only what looks like a fact counts.
func unstated(text string, stated, numbers map[string]bool, everyWord bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, loc := range tokenPattern.FindAllStringIndex(text, -1) {
		tok := text[loc[0]:loc[1]]
		key := strings.ToLower(tok)
		if stated[key] || seen[key] || numbers[normalizeNumber(tok)] {
			continue
		}
		name := capitalized(tok) && !sentenceStart(text, loc[0])
		if everyWord || name || strongTerm(tok) || strings.IndexFunc(tok, unicode.IsDigit) >= 0 {
			seen[key] = true
			out = append(out, tok)
		}
	}
	return out
}
