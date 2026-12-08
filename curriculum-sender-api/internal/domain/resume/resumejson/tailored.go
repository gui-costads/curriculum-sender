package resumejson

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// The TailoredResume uses the resume schema with one difference: each
// highlight is {"text": "...", "source": N}, where N is the index of the
// base highlight it rewrites (see CLAUDE.md). It lives in this package so the
// schema stays defined in one place, and the shared parts (contact, dates,
// education...) reuse the resume conversion.

type tailoredJSON struct {
	Name           string                   `json:"name"`
	Headline       string                   `json:"headline"`
	Summary        string                   `json:"summary"`
	Contact        contactJSON              `json:"contact"`
	Skills         []string                 `json:"skills"`
	Experiences    []tailoredExperienceJSON `json:"experiences"`
	Education      []educationJSON          `json:"education"`
	Certifications []certificationJSON      `json:"certifications"`
	Languages      []languageJSON           `json:"languages"`
}

type tailoredExperienceJSON struct {
	Company    string          `json:"company"`
	Role       string          `json:"role"`
	StartDate  string          `json:"startDate"`
	EndDate    *string         `json:"endDate"`
	Highlights []highlightJSON `json:"highlights"`
}

type highlightJSON struct {
	Text string `json:"text"`
	// A pointer tells "source": 0 apart from a missing source, which would
	// otherwise silently point to the first highlight.
	Source *int `json:"source"`
}

// UnmarshalTailored parses a TailoredResume document. Like Unmarshal, it
// checks the format only; fabrication is checked by tailoring.DetectFabrication.
func UnmarshalTailored(data []byte) (tailoring.Content, error) {
	var doc tailoredJSON
	if err := decodeStrict(data, &doc); err != nil {
		return tailoring.Content{}, err
	}

	// Reuse the resume conversion for everything but the highlights.
	base := resumeJSON{
		Name: doc.Name, Headline: doc.Headline, Summary: doc.Summary,
		Contact: doc.Contact, Skills: doc.Skills,
		Education: doc.Education, Certifications: doc.Certifications, Languages: doc.Languages,
	}
	var errs []error
	for i, e := range doc.Experiences {
		base.Experiences = append(base.Experiences, experienceJSON{
			Company: e.Company, Role: e.Role, StartDate: e.StartDate, EndDate: e.EndDate,
		})
		for j, h := range e.Highlights {
			if h.Source == nil {
				errs = append(errs, fmt.Errorf("%w: experiences[%d].highlights[%d].source is required", ErrInvalidJSON, i, j))
			}
		}
	}
	r, err := base.toDomain()
	if err := errors.Join(append(errs, err)...); err != nil {
		return tailoring.Content{}, err
	}

	c := tailoring.Content{
		Name: r.Name, Headline: r.Headline, Summary: r.Summary,
		Contact: r.Contact, Skills: r.Skills,
		Education: r.Education, Certifications: r.Certifications, Languages: r.Languages,
	}
	for i, e := range r.Experiences {
		c.Experiences = append(c.Experiences, tailoring.Experience{
			Company: e.Company, Role: e.Role, Period: e.Period,
			Highlights: mapSlice(doc.Experiences[i].Highlights, func(h highlightJSON) tailoring.Highlight {
				return tailoring.Highlight{Text: h.Text, Source: *h.Source}
			}),
		})
	}
	return c, nil
}

// MarshalTailored renders a TailoredResume with the same conventions as
// Marshal: lists are [] and a current job has "endDate": null.
func MarshalTailored(c tailoring.Content) ([]byte, error) {
	base := toJSON(resume.Resume{
		Name: c.Name, Headline: c.Headline, Summary: c.Summary,
		Contact: c.Contact, Skills: c.Skills,
		Experiences: mapSlice(c.Experiences, func(e tailoring.Experience) resume.Experience {
			return resume.Experience{Company: e.Company, Role: e.Role, Period: e.Period}
		}),
		Education: c.Education, Certifications: c.Certifications, Languages: c.Languages,
	})

	doc := tailoredJSON{
		Name: base.Name, Headline: base.Headline, Summary: base.Summary,
		Contact: base.Contact, Skills: base.Skills,
		Experiences: []tailoredExperienceJSON{},
		Education:   base.Education, Certifications: base.Certifications, Languages: base.Languages,
	}
	for i, e := range base.Experiences {
		doc.Experiences = append(doc.Experiences, tailoredExperienceJSON{
			Company: e.Company, Role: e.Role, StartDate: e.StartDate, EndDate: e.EndDate,
			Highlights: orEmpty(mapSlice(c.Experiences[i].Highlights, func(h tailoring.Highlight) highlightJSON {
				return highlightJSON{Text: h.Text, Source: &h.Source}
			})),
		})
	}
	return json.Marshal(doc)
}
