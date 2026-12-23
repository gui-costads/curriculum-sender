// Package resumejson is the single definition of the resume JSON schema
// (see CLAUDE.md). The same schema is the API contract, the jsonb stored in
// Postgres and, later, the format exchanged with the LLM — so it lives here,
// once (DRY), instead of in each adapter.
//
// It lives beside the domain, not inside it, so the domain types stay free of
// `json:"..."` tags and of any serialization concern.
package resumejson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// ErrInvalidJSON is returned when the document is not valid JSON or does not
// match the schema (unknown field, wrong type, ...).
var ErrInvalidJSON = errors.New("invalid resume JSON")

// The *JSON types below describe the wire format. Struct tags tell
// encoding/json which JSON key maps to which Go field.
type resumeJSON struct {
	Name           string              `json:"name"`
	Headline       string              `json:"headline"`
	Summary        string              `json:"summary"`
	Contact        contactJSON         `json:"contact"`
	Skills         []string            `json:"skills"`
	Experiences    []experienceJSON    `json:"experiences"`
	Projects       []projectJSON       `json:"projects"` // absent in versions saved before it existed
	Education      []educationJSON     `json:"education"`
	Certifications []certificationJSON `json:"certifications"`
	Languages      []languageJSON      `json:"languages"`
}

type contactJSON struct {
	Email    string     `json:"email"`
	Phone    string     `json:"phone"`
	Location string     `json:"location"`
	Links    []linkJSON `json:"links"`
}

type linkJSON struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type experienceJSON struct {
	Company   string `json:"company"`
	Role      string `json:"role"`
	StartDate string `json:"startDate"`
	// A pointer distinguishes JSON null (current job) from a date string.
	EndDate    *string  `json:"endDate"`
	Highlights []string `json:"highlights"`
}

type projectJSON struct {
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Highlights []string `json:"highlights"`
}

type educationJSON struct {
	Institution string `json:"institution"`
	Degree      string `json:"degree"`
	StartDate   string `json:"startDate"`
	EndDate     string `json:"endDate"`
}

type certificationJSON struct {
	Name   string `json:"name"`
	Issuer string `json:"issuer"`
	Date   string `json:"date"`
}

type languageJSON struct {
	Name  string `json:"name"`
	Level string `json:"level"`
}

// Unmarshal parses a resume document. It checks the format only (JSON shape
// and date syntax); business rules are checked by resume.Resume.Validate.
func Unmarshal(data []byte) (resume.Resume, error) {
	var doc resumeJSON
	if err := decodeStrict(data, &doc); err != nil {
		return resume.Resume{}, err
	}
	return doc.toDomain()
}

// decodeStrict decodes exactly one JSON document into v, rejecting unknown
// fields and trailing data.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a typo like "nmae" must fail, not be silently dropped
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: unexpected data after the document", ErrInvalidJSON)
	}
	return nil
}

func (d resumeJSON) toDomain() (resume.Resume, error) {
	var errs []error
	date := func(field, value string) resume.YearMonth {
		if value == "" {
			return resume.YearMonth{}
		}
		ym, err := resume.ParseYearMonth(value)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", field, err))
		}
		return ym
	}

	r := resume.Resume{
		Name:     d.Name,
		Headline: d.Headline,
		Summary:  d.Summary,
		Contact: resume.Contact{
			Email:    d.Contact.Email,
			Phone:    d.Contact.Phone,
			Location: d.Contact.Location,
			Links:    mapSlice(d.Contact.Links, func(l linkJSON) resume.Link { return resume.Link(l) }),
		},
		Skills: nilIfEmpty(d.Skills),
		Projects: mapSlice(d.Projects, func(p projectJSON) resume.Project {
			return resume.Project{Name: p.Name, URL: p.URL, Highlights: nilIfEmpty(p.Highlights)}
		}),
		Languages: mapSlice(d.Languages, func(l languageJSON) resume.Language {
			return resume.Language(l)
		}),
	}
	for i, e := range d.Experiences {
		end := ""
		if e.EndDate != nil {
			end = *e.EndDate
		}
		r.Experiences = append(r.Experiences, resume.Experience{
			Company: e.Company,
			Role:    e.Role,
			Period: resume.Period{
				Start: date(fmt.Sprintf("experiences[%d].startDate", i), e.StartDate),
				End:   date(fmt.Sprintf("experiences[%d].endDate", i), end),
			},
			Highlights: nilIfEmpty(e.Highlights),
		})
	}
	for i, e := range d.Education {
		r.Education = append(r.Education, resume.Education{
			Institution: e.Institution,
			Degree:      e.Degree,
			Period: resume.Period{
				Start: date(fmt.Sprintf("education[%d].startDate", i), e.StartDate),
				End:   date(fmt.Sprintf("education[%d].endDate", i), e.EndDate),
			},
		})
	}
	for i, c := range d.Certifications {
		r.Certifications = append(r.Certifications, resume.Certification{
			Name:   c.Name,
			Issuer: c.Issuer,
			Date:   date(fmt.Sprintf("certifications[%d].date", i), c.Date),
		})
	}

	if err := errors.Join(errs...); err != nil {
		return resume.Resume{}, err
	}
	return r, nil
}

// Marshal renders a resume in the schema. Lists are always [] (never null)
// and a current job has "endDate": null.
func Marshal(r resume.Resume) ([]byte, error) {
	return json.Marshal(toJSON(r))
}

func toJSON(r resume.Resume) resumeJSON {
	return resumeJSON{
		Name:     r.Name,
		Headline: r.Headline,
		Summary:  r.Summary,
		Contact: contactJSON{
			Email:    r.Contact.Email,
			Phone:    r.Contact.Phone,
			Location: r.Contact.Location,
			Links:    orEmpty(mapSlice(r.Contact.Links, func(l resume.Link) linkJSON { return linkJSON(l) })),
		},
		Skills: orEmpty(r.Skills),
		Experiences: orEmpty(mapSlice(r.Experiences, func(e resume.Experience) experienceJSON {
			var end *string
			if !e.Period.IsCurrent() {
				s := e.Period.End.String()
				end = &s
			}
			return experienceJSON{
				Company:    e.Company,
				Role:       e.Role,
				StartDate:  e.Period.Start.String(),
				EndDate:    end,
				Highlights: orEmpty(e.Highlights),
			}
		})),
		Projects: orEmpty(mapSlice(r.Projects, func(p resume.Project) projectJSON {
			return projectJSON{Name: p.Name, URL: p.URL, Highlights: orEmpty(p.Highlights)}
		})),
		Education: orEmpty(mapSlice(r.Education, func(e resume.Education) educationJSON {
			return educationJSON{
				Institution: e.Institution,
				Degree:      e.Degree,
				StartDate:   e.Period.Start.String(),
				EndDate:     e.Period.End.String(),
			}
		})),
		Certifications: orEmpty(mapSlice(r.Certifications, func(c resume.Certification) certificationJSON {
			return certificationJSON{Name: c.Name, Issuer: c.Issuer, Date: c.Date.String()}
		})),
		Languages: orEmpty(mapSlice(r.Languages, func(l resume.Language) languageJSON { return languageJSON(l) })),
	}
}

// Canonical form of lists:
//   - in the domain, an empty list is always nil (see nilIfEmpty), so a resume
//     read back from storage is reflect.DeepEqual to the one saved;
//   - in JSON, a list is always [] and never null (see orEmpty), so clients can
//     iterate without null checks.

// mapSlice converts every element with f; an empty input gives nil.
func mapSlice[From, To any](in []From, f func(From) To) []To {
	if len(in) == 0 {
		return nil
	}
	out := make([]To, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

func nilIfEmpty[T any](s []T) []T {
	if len(s) == 0 {
		return nil
	}
	return s
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
