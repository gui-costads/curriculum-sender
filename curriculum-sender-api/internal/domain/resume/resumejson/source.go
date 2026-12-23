package resumejson

import "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"

// SourceJSON is a cited highlight: {"experience": N, "highlight": M} or
// {"project": N, "highlight": M}. The first form is how letters were stored
// before projects existed, so they still read the same. One definition for
// the API, the database and the chat's context.
type SourceJSON struct {
	Experience *int `json:"experience,omitempty"` // pointers: 0 is a valid index
	Project    *int `json:"project,omitempty"`
	Highlight  int  `json:"highlight"`
}

func NewSource(r tailoring.HighlightRef) SourceJSON {
	if r.Section == tailoring.InProjects {
		return SourceJSON{Project: &r.Entry, Highlight: r.Highlight}
	}
	return SourceJSON{Experience: &r.Entry, Highlight: r.Highlight}
}

func (s SourceJSON) Ref() tailoring.HighlightRef {
	ref := tailoring.HighlightRef{Highlight: s.Highlight}
	switch {
	case s.Project != nil:
		ref.Section, ref.Entry = tailoring.InProjects, *s.Project
	case s.Experience != nil:
		ref.Entry = *s.Experience
	}
	return ref
}
