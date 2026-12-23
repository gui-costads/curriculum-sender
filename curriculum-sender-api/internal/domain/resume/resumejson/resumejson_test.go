package resumejson

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

const fullJSON = `{
  "name": "Ada Lovelace",
  "headline": "Backend Developer",
  "summary": "Backend developer focused on Go.",
  "contact": {
    "email": "ada@example.com", "phone": "+44 1234", "location": "London",
    "links": [{ "label": "GitHub", "url": "https://github.com/ada" }]
  },
  "skills": ["Go", "PostgreSQL"],
  "experiences": [
    { "company": "Analytical Engines", "role": "Backend Developer",
      "startDate": "2022-01", "endDate": null, "highlights": ["Built the payment API"] },
    { "company": "Babbage & Co", "role": "Intern",
      "startDate": "2020-03", "endDate": "2021-12", "highlights": [] }
  ],
  "projects": [{ "name": "Engine", "url": "https://github.com/ada/engine", "highlights": ["Wrote it in Go"] }],
  "education": [
    { "institution": "University of London", "degree": "BSc", "startDate": "2018-02", "endDate": "" }
  ],
  "certifications": [{ "name": "AWS Developer", "issuer": "AWS", "date": "2023-05" }],
  "languages": [{ "name": "English", "level": "Native" }]
}`

func TestUnmarshal_FullDocument(t *testing.T) {
	r, err := Unmarshal([]byte(fullJSON))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if r.Name != "Ada Lovelace" || r.Headline != "Backend Developer" {
		t.Errorf("name/headline = %q/%q", r.Name, r.Headline)
	}
	if r.Contact.Links[0].URL != "https://github.com/ada" {
		t.Errorf("contact link = %q", r.Contact.Links[0].URL)
	}
	if !reflect.DeepEqual(r.Skills, []string{"Go", "PostgreSQL"}) {
		t.Errorf("skills = %v", r.Skills)
	}
	if !r.Experiences[0].Period.IsCurrent() {
		t.Error(`"endDate": null should mean a current job`)
	}
	if got := r.Experiences[1].Period.End.String(); got != "2021-12" {
		t.Errorf("experience 1 end = %q, want 2021-12", got)
	}
	if !r.Education[0].Period.End.IsZero() {
		t.Error(`empty education "endDate" should be the zero YearMonth`)
	}
	if got := r.Certifications[0].Date.String(); got != "2023-05" {
		t.Errorf("certification date = %q", got)
	}
	if want := []resume.Project{{Name: "Engine", URL: "https://github.com/ada/engine", Highlights: []string{"Wrote it in Go"}}}; !reflect.DeepEqual(r.Projects, want) {
		t.Errorf("projects = %+v, want %+v", r.Projects, want)
	}
	if r.Languages[0].Level != "Native" {
		t.Errorf("language level = %q", r.Languages[0].Level)
	}
}

func TestMarshal_RoundTrip(t *testing.T) {
	original, err := Unmarshal([]byte(fullJSON))
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	data, err := Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	again, err := Unmarshal(data)
	if err != nil {
		t.Fatalf("unmarshal again: %v\n%s", err, data)
	}

	if !reflect.DeepEqual(original, again) {
		t.Errorf("round trip changed the resume:\n before %+v\n after  %+v", original, again)
	}
}

// In Go a nil slice and an empty slice print the same ("[]") but are not
// equal for reflect.DeepEqual. Decoding empty lists to nil keeps one
// canonical form, so a resume read back from storage equals the one saved.
// (Found by the Postgres integration test.)
func TestRoundTrip_FromDomainKeepsEmptyListsNil(t *testing.T) {
	start, _ := resume.ParseYearMonth("2022-01")
	original := resume.Resume{
		Name:        "Ada",
		Experiences: []resume.Experience{{Company: "X", Role: "Dev", Period: resume.Period{Start: start}}},
	}

	data, err := Marshal(original) // empty lists are written as []
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	back, err := Unmarshal(data)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if !reflect.DeepEqual(original, back) {
		t.Errorf("round trip changed the resume:\n before %#v\n after  %#v", original, back)
	}
}

func TestMarshal_ShapesForClients(t *testing.T) {
	r := resume.Resume{
		Name:        "Ada",
		Experiences: []resume.Experience{{Company: "X", Role: "Dev"}}, // current job, nil slices
	}

	data, err := Marshal(r)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	exp := doc["experiences"].([]any)[0].(map[string]any)
	if v, ok := exp["endDate"]; !ok || v != nil {
		t.Errorf(`current job endDate = %v (present=%v), want null`, v, ok)
	}
	for _, key := range []string{"skills", "projects", "education", "certifications", "languages"} {
		if _, isList := doc[key].([]any); !isList {
			t.Errorf("%s = %v, want [] (never null) so clients can iterate safely", key, doc[key])
		}
	}
}

func TestUnmarshal_Errors(t *testing.T) {
	tests := []struct {
		name string
		json string
		want error
	}{
		{"malformed JSON", `{"name": `, ErrInvalidJSON},
		{"unknown field (typo)", `{"nmae": "Ada"}`, ErrInvalidJSON},
		{"wrong type", `{"skills": "Go"}`, ErrInvalidJSON},
		{"two documents", `{} {}`, ErrInvalidJSON},
		{"invalid experience date", `{"experiences": [{"startDate": "01/2022"}]}`, resume.ErrInvalidYearMonth},
		{"invalid certification date", `{"certifications": [{"date": "2023"}]}`, resume.ErrInvalidYearMonth},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Unmarshal([]byte(tt.json))
			if !errors.Is(err, tt.want) {
				t.Errorf("Unmarshal error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUnmarshal_DateErrorSaysWhere(t *testing.T) {
	_, err := Unmarshal([]byte(`{"experiences": [{}, {"startDate": "bad"}]}`))
	if err == nil || !strings.Contains(err.Error(), "experiences[1].startDate") {
		t.Errorf("error = %v, want it to point at experiences[1].startDate", err)
	}
}

// Versions saved before projects existed have no such key.
func TestUnmarshal_WithoutProjects(t *testing.T) {
	r, err := Unmarshal([]byte(`{"name": "Ada"}`))
	if err != nil || r.Projects != nil {
		t.Errorf("got %+v, %v; want no projects", r.Projects, err)
	}
	c, err := UnmarshalTailored([]byte(`{"name": "Ada"}`))
	if err != nil || c.Projects != nil {
		t.Errorf("tailored: got %+v, %v; want no projects", c.Projects, err)
	}
}
