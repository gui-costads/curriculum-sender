// Package tailoring models the TailoredResume: a ResumeVersion rewritten for
// one JobPosting, containing only facts that exist in that ResumeVersion.
package tailoring

import "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"

// Content is what the LLM produces for a TailoredResume. It mirrors the
// resume schema; the only structural difference is that each highlight
// points back to the base highlight it rewrites (Highlight.Source).
type Content struct {
	Name           string
	Headline       string
	Summary        string
	Contact        resume.Contact
	Skills         []string
	Experiences    []Experience
	Projects       []Project
	Education      []resume.Education
	Certifications []resume.Certification
	Languages      []Language
}

// Language is the same value as in the resume (a type alias, not a new type).
type Language = resume.Language

// Experience is a base experience with rewritten highlights.
type Experience struct {
	Company    string
	Role       string
	Period     resume.Period
	Highlights []Highlight
}

// Project is a base project with rewritten highlights.
type Project struct {
	Name       string
	URL        string
	Highlights []Highlight
}

// Highlight is a rewritten highlight. Source is the index of the original
// highlight in the same experience or project of the ResumeVersion — a positional
// reference is safe because a ResumeVersion never changes.
type Highlight struct {
	Text   string
	Source int
}

// Translation says whether the TailoredResume is written in another language
// than the resume. Only then may roles and degrees differ (translated).
// A named type makes call sites readable: DetectFabrication(b, c, Translated)
// instead of DetectFabrication(b, c, true).
type Translation bool

const (
	SameLanguage Translation = false
	Translated   Translation = true
)
