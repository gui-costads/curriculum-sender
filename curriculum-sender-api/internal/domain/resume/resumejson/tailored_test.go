package resumejson

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

const tailoredDoc = `{
  "name": "Ana Souza",
  "headline": "Backend Engineer",
  "summary": "Go developer.",
  "contact": {"email": "ana@example.com", "phone": "", "location": "Recife", "links": [{"label": "GitHub", "url": "https://github.com/ana"}]},
  "skills": ["Go", "PostgreSQL"],
  "experiences": [{
    "company": "Acme", "role": "Developer", "startDate": "2022-03", "endDate": null,
    "highlights": [{"text": "Built the billing API in Go", "source": 1}, {"text": "Cut latency by 30%", "source": 0}]
  }],
  "projects": [{"name": "Engine", "url": "https://github.com/ana/engine", "highlights": [{"text": "Wrote it in Go", "source": 2}]}],
  "education": [{"institution": "UFPE", "degree": "BSc", "startDate": "2016-02", "endDate": "2020-12"}],
  "certifications": [{"name": "CKA", "issuer": "CNCF", "date": "2023-05"}],
  "languages": [{"name": "English", "level": "Fluent"}]
}`

func mustYM(t *testing.T, s string) resume.YearMonth {
	t.Helper()
	ym, err := resume.ParseYearMonth(s)
	if err != nil {
		t.Fatal(err)
	}
	return ym
}

func TestUnmarshalTailored_FullDocument(t *testing.T) {
	got, err := UnmarshalTailored([]byte(tailoredDoc))
	if err != nil {
		t.Fatalf("UnmarshalTailored: %v", err)
	}
	want := tailoring.Content{
		Name:     "Ana Souza",
		Headline: "Backend Engineer",
		Summary:  "Go developer.",
		Contact: resume.Contact{
			Email: "ana@example.com", Location: "Recife",
			Links: []resume.Link{{Label: "GitHub", URL: "https://github.com/ana"}},
		},
		Skills: []string{"Go", "PostgreSQL"},
		Experiences: []tailoring.Experience{{
			Company: "Acme", Role: "Developer",
			Period: resume.Period{Start: mustYM(t, "2022-03")},
			Highlights: []tailoring.Highlight{
				{Text: "Built the billing API in Go", Source: 1},
				{Text: "Cut latency by 30%", Source: 0},
			},
		}},
		Projects: []tailoring.Project{{
			Name: "Engine", URL: "https://github.com/ana/engine",
			Highlights: []tailoring.Highlight{{Text: "Wrote it in Go", Source: 2}},
		}},
		Education: []resume.Education{{
			Institution: "UFPE", Degree: "BSc",
			Period: resume.Period{Start: mustYM(t, "2016-02"), End: mustYM(t, "2020-12")},
		}},
		Certifications: []resume.Certification{{Name: "CKA", Issuer: "CNCF", Date: mustYM(t, "2023-05")}},
		Languages:      []tailoring.Language{{Name: "English", Level: "Fluent"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestMarshalTailored_RoundTrip(t *testing.T) {
	c, err := UnmarshalTailored([]byte(tailoredDoc))
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalTailored(c)
	if err != nil {
		t.Fatal(err)
	}
	back, err := UnmarshalTailored(data)
	if err != nil {
		t.Fatalf("re-reading marshalled document: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(back, c) {
		t.Errorf("round trip changed the content:\n got  %+v\n want %+v", back, c)
	}
}

func TestMarshalTailored_ShapesForClients(t *testing.T) {
	data, err := MarshalTailored(tailoring.Content{
		Name: "Ana",
		Experiences: []tailoring.Experience{{
			Company: "Acme", Role: "Dev",
			Period:     resume.Period{Start: resume.YearMonth{}},
			Highlights: []tailoring.Highlight{{Text: "x", Source: 0}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{"skills", "projects", "education", "certifications", "languages"} {
		if v, ok := doc[list].([]any); !ok || len(v) != 0 {
			t.Errorf("%s = %#v, want []", list, doc[list])
		}
	}
	exp := doc["experiences"].([]any)[0].(map[string]any)
	if exp["endDate"] != nil {
		t.Errorf("endDate = %#v, want null for a current job", exp["endDate"])
	}
	h := exp["highlights"].([]any)[0].(map[string]any)
	if h["text"] != "x" || h["source"] != float64(0) {
		t.Errorf("highlight = %#v, want {text: x, source: 0}", h)
	}
}

func TestUnmarshalTailored_Errors(t *testing.T) {
	tests := []struct {
		name    string
		doc     string
		wantErr error
		inMsg   string
	}{
		{"not JSON", `{`, ErrInvalidJSON, ""},
		{"unknown field", `{"name": "Ana", "nmae": "x"}`, ErrInvalidJSON, "nmae"},
		{"highlight as plain string", `{"experiences": [{"highlights": ["x"]}]}`, ErrInvalidJSON, ""},
		{"missing source", `{"experiences": [{"company": "A", "role": "B", "startDate": "2020-01", "highlights": [{"text": "x"}]}]}`, ErrInvalidJSON, "experiences[0].highlights[0].source"},
		{"bad date", `{"experiences": [{"company": "A", "role": "B", "startDate": "2020/01"}]}`, nil, "experiences[0].startDate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := UnmarshalTailored([]byte(tt.doc))
			if err == nil {
				t.Fatal("expected an error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.inMsg) {
				t.Errorf("err = %q, want it to mention %q", err, tt.inMsg)
			}
		})
	}
}

func TestUnmarshalTailored_ProjectHighlightNeedsSource(t *testing.T) {
	_, err := UnmarshalTailored([]byte(`{"projects": [{"name": "Engine", "highlights": [{"text": "x"}]}]}`))
	if !errors.Is(err, ErrInvalidJSON) || !strings.Contains(err.Error(), "projects[0].highlights[0].source") {
		t.Errorf("err = %v, want the missing source of the project highlight", err)
	}
}

func TestSourceJSON_RoundTrip(t *testing.T) {
	for want, ref := range map[string]tailoring.HighlightRef{
		`{"experience":0,"highlight":2}`: {Entry: 0, Highlight: 2}, // as letters were stored before projects
		`{"project":1,"highlight":0}`:    {Section: tailoring.InProjects, Entry: 1},
	} {
		data, err := json.Marshal(NewSource(ref))
		if err != nil || string(data) != want {
			t.Errorf("got %s, %v; want %s", data, err, want)
		}
		var back SourceJSON
		if err := json.Unmarshal(data, &back); err != nil || back.Ref() != ref {
			t.Errorf("%s read back as %+v, %v", data, back.Ref(), err)
		}
	}
}
