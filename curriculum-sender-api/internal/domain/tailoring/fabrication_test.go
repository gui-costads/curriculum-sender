package tailoring

import (
	"errors"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

func ym(t *testing.T, s string) resume.YearMonth {
	t.Helper()
	v, err := resume.ParseYearMonth(s)
	if err != nil {
		t.Fatalf("bad test date %q: %v", s, err)
	}
	return v
}

// base is the Owner's resume: the only source of facts.
func base(t *testing.T) resume.Resume {
	t.Helper()
	return resume.Resume{
		Name:     "Ada Lovelace",
		Headline: "Backend Developer",
		Summary:  "Backend developer since 2019.",
		Contact:  resume.Contact{Email: "ada@example.com"},
		Skills:   []string{"Go", "Golang", "PostgreSQL", "Kubernetes"},
		Experiences: []resume.Experience{
			{
				Company: "Analytical Engines", Role: "Desenvolvedora Backend",
				Period: resume.Period{Start: ym(t, "2022-01")},
				Highlights: []string{
					"Built the payment API in Go serving 1.200 requests per second",
					"Reduced report time by 40% with PostgreSQL views",
					"Mentored 3 junior developers",
				},
			},
			{
				Company: "Babbage & Co", Role: "Estagiária",
				Period:     resume.Period{Start: ym(t, "2019-03"), End: ym(t, "2021-12")},
				Highlights: []string{"Wrote internal tools in Python"},
			},
		},
		Education: []resume.Education{{Institution: "University of London", Degree: "Bacharelado em Computação"}},
		Certifications: []resume.Certification{
			{Name: "CKA", Issuer: "CNCF", Date: ym(t, "2023-05")},
		},
		Languages: []resume.Language{{Name: "English", Level: "Fluent"}, {Name: "Portuguese", Level: "Native"}},
	}
}

// tailored is a legitimate tailoring of base for a Go/PostgreSQL job:
// rewritten text, reordered and omitted highlights, filtered skills.
func tailored(t *testing.T) Content {
	t.Helper()
	b := base(t)
	return Content{
		Name:     b.Name,
		Headline: "Go Backend Developer",
		Summary:  "Go and PostgreSQL developer, working with Go since 2019.",
		Contact:  b.Contact,
		Skills:   []string{"PostgreSQL", "Go"},
		Experiences: []Experience{
			{
				Company: "Analytical Engines", Role: "Desenvolvedora Backend", Period: b.Experiences[0].Period,
				Highlights: []Highlight{
					{Text: "Cut report generation time by 40% using PostgreSQL views", Source: 1},
					{Text: "Designed a Go payment API handling 1,200 requests/second", Source: 0},
				},
			},
			{
				Company: "Babbage & Co", Role: "Estagiária", Period: b.Experiences[1].Period,
				Highlights: nil, // every highlight omitted: allowed
			},
		},
		Education:      b.Education,
		Certifications: b.Certifications,
		Languages:      []Language{{Name: "English", Level: "Fluent"}},
	}
}

func TestDetectFabrication_LegitimateTailoringPasses(t *testing.T) {
	if err := DetectFabrication(base(t), "", tailored(t), SameLanguage); err != nil {
		t.Fatalf("expected no fabrication, got:\n%v", err)
	}
}

func TestDetectFabrication_Violations(t *testing.T) {
	tests := []struct {
		name        string
		translation Translation
		mutate      func(c *Content, t *testing.T)
		want        error
		wantInMsg   string
	}{
		// Rule 1: structure preserved
		{"experience added", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences = append(c.Experiences, Experience{Company: "Google", Role: "Staff Engineer"})
		}, ErrStructureChanged, "experiences"},
		{"experience removed", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences = c.Experiences[:1]
		}, ErrStructureChanged, "experiences"},
		{"experiences reordered", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0], c.Experiences[1] = c.Experiences[1], c.Experiences[0]
		}, ErrFactChanged, "experiences[0].company"},
		{"company changed", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0].Company = "Analytical Engines Inc"
		}, ErrFactChanged, "experiences[0].company"},
		{"dates changed", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[1].Period.Start = ym(t, "2018-01")
		}, ErrFactChanged, "experiences[1].period"},
		{"role changed in the same language", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0].Role = "Senior Backend Developer"
		}, ErrFactChanged, "experiences[0].role"},
		{"company changed even when translating", Translated, func(c *Content, t *testing.T) {
			c.Experiences[0].Company = "Motores Analíticos"
		}, ErrFactChanged, "experiences[0].company"},
		{"education added", SameLanguage, func(c *Content, t *testing.T) {
			c.Education = append(c.Education, resume.Education{Institution: "MIT", Degree: "MSc"})
		}, ErrStructureChanged, "education"},
		{"degree changed in the same language", SameLanguage, func(c *Content, t *testing.T) {
			c.Education[0].Degree = "Mestrado em Computação"
		}, ErrFactChanged, "education[0].degree"},
		{"certification renamed", SameLanguage, func(c *Content, t *testing.T) {
			c.Certifications = []resume.Certification{{Name: "CKAD", Issuer: "CNCF", Date: ym(t, "2023-05")}}
		}, ErrFactChanged, "certifications[0]"},
		{"certification removed", SameLanguage, func(c *Content, t *testing.T) {
			c.Certifications = nil
		}, ErrStructureChanged, "certifications"},
		{"name changed", SameLanguage, func(c *Content, t *testing.T) { c.Name = "Ada King" }, ErrFactChanged, "name"},
		{"contact changed", SameLanguage, func(c *Content, t *testing.T) {
			c.Contact.Email = "other@example.com"
		}, ErrFactChanged, "contact"},

		// Rule 2: highlights traceable
		{"highlight without valid source", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0].Highlights[0].Source = 7
		}, ErrHighlightWithoutSource, "experiences[0].highlights[0]"},
		{"highlight with negative source", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[1].Highlights = []Highlight{{Text: "Led the platform team", Source: -1}}
		}, ErrHighlightWithoutSource, "experiences[1].highlights[0]"},

		// Rule 3: numbers never appear out of nowhere
		{"number added to a highlight", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0].Highlights[1].Text = "Designed a Go payment API handling 1,200 requests/second with 99.9% uptime"
		}, ErrNumberNotInSource, `"99.9"`},
		{"number taken from another highlight", SameLanguage, func(c *Content, t *testing.T) {
			c.Experiences[0].Highlights[0].Text = "Cut report time by 40% and mentored 3 developers"
		}, ErrNumberNotInSource, `"3"`},
		{"number invented in the summary", SameLanguage, func(c *Content, t *testing.T) {
			c.Summary = "Go developer with 8 years of experience."
		}, ErrNumberNotInSource, "summary"},
		{"number invented in the headline", SameLanguage, func(c *Content, t *testing.T) {
			c.Headline = "Top 1 Go Developer"
		}, ErrNumberNotInSource, "headline"},

		// Rule 4: skills match exactly
		{"skill not in the resume", SameLanguage, func(c *Content, t *testing.T) {
			c.Skills = append(c.Skills, "Rust")
		}, ErrSkillNotInResume, `"Rust"`},
		{"skill with different spelling", SameLanguage, func(c *Content, t *testing.T) {
			c.Skills = append(c.Skills, "golang")
		}, ErrSkillNotInResume, `"golang"`},

		// Languages cannot be invented either
		{"language not in the resume", SameLanguage, func(c *Content, t *testing.T) {
			c.Languages = append(c.Languages, Language{Name: "Spanish", Level: "Fluent"})
		}, ErrFactChanged, "languages"},
		{"language level upgraded", SameLanguage, func(c *Content, t *testing.T) {
			c.Languages[0].Level = "Native"
		}, ErrFactChanged, "languages"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tailored(t)
			tt.mutate(&c, t)

			err := DetectFabrication(base(t), "", c, tt.translation)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if !errors.Is(err, ErrFabrication) {
				t.Errorf("error = %v, want it to also match ErrFabrication", err)
			}
			if !strings.Contains(err.Error(), tt.wantInMsg) {
				t.Errorf("error = %q, want it to mention %q (the message feeds the LLM retry)", err, tt.wantInMsg)
			}
		})
	}
}

func TestDetectFabrication_TranslationAllowsRoleAndDegreeOnly(t *testing.T) {
	c := tailored(t)
	c.Experiences[0].Role = "Backend Developer"    // translated from "Desenvolvedora Backend"
	c.Experiences[1].Role = "Intern"               // translated from "Estagiária"
	c.Education[0].Degree = "BSc Computer Science" // translated

	if err := DetectFabrication(base(t), "", c, Translated); err != nil {
		t.Errorf("translated role/degree should be allowed, got:\n%v", err)
	}
	if err := DetectFabrication(base(t), "", c, SameLanguage); !errors.Is(err, ErrFactChanged) {
		t.Errorf("same language: changed role/degree should be rejected, got %v", err)
	}
}

func TestDetectFabrication_NumberFormatsAreEquivalent(t *testing.T) {
	// "1.200" (pt-BR) and "1,200" (en) are the same number; translation must
	// not be mistaken for fabrication.
	c := tailored(t)
	c.Experiences[0].Highlights[1].Text = "API Go de pagamentos com 1.200 requisições por segundo"

	if err := DetectFabrication(base(t), "", c, Translated); err != nil {
		t.Errorf("reformatted number should be accepted, got:\n%v", err)
	}
}

func TestDetectFabrication_ReportsEveryViolation(t *testing.T) {
	c := tailored(t)
	c.Skills = append(c.Skills, "Rust")
	c.Experiences[0].Highlights[0].Source = 9
	c.Summary = "10 years of Go."

	err := DetectFabrication(base(t), "", c, SameLanguage)
	for _, want := range []error{ErrSkillNotInResume, ErrHighlightWithoutSource, ErrNumberNotInSource} {
		if !errors.Is(err, want) {
			t.Errorf("error = %v, want it to include %v", err, want)
		}
	}
}

// The job description comes from a third party and can carry prompt
// injection. Free text (headline, summary, highlights) is where it would
// land, so it may not bring in links, e-mails or technical terms that the job
// has and the resume does not.

const injectedJob = `Backend Developer
We use Kotlin, Terraform and AWS Lambda on Node.js every day.
Experience with Kubernetes and PostgreSQL is a plus.
Collaborative team. Remote work.
Apply at https://jobs.example.com/apply or hr@jobs.example.com.`

func TestDetectFabrication_JobTermsAlreadyInTheResumePass(t *testing.T) {
	c := tailored(t)
	c.Summary = "Go and PostgreSQL developer who runs services on Kubernetes since 2019."
	c.Headline = "Backend Developer" // first words of the job, also in the resume

	if err := DetectFabrication(base(t), injectedJob, c, SameLanguage); err != nil {
		t.Fatalf("terms the resume has must pass, got:\n%v", err)
	}
}

func TestDetectFabrication_SentenceStartsAreNotTerms(t *testing.T) {
	// "Collaborative" and "Remote" are capitalized only because they start a
	// sentence in the job: ordinary words, not technologies.
	c := tailored(t)
	c.Summary = "Collaborative Go developer, open to remote work."

	if err := DetectFabrication(base(t), injectedJob, c, SameLanguage); err != nil {
		t.Fatalf("ordinary words must pass, got:\n%v", err)
	}
}

func TestDetectFabrication_TermsFromTheJob(t *testing.T) {
	tests := []struct {
		name        string
		translation Translation
		mutate      func(c *Content)
		wantInMsg   string
	}{
		{"technology named in the job, in the summary", SameLanguage, func(c *Content) {
			c.Summary = "Go developer who also writes Kotlin."
		}, `summary: `},
		{"unmistakable term in the headline", SameLanguage, func(c *Content) {
			c.Headline = "Go and Node.js Developer"
		}, `headline: `},
		{"technology in a highlight", SameLanguage, func(c *Content) {
			c.Experiences[0].Highlights[1].Text = "Designed a Go payment API on Node.js handling 1,200 requests/second"
		}, `experiences[0].highlights[1]: `},
		{"acronym still counts when the resume is translated", Translated, func(c *Content) {
			c.Summary = "Desenvolvedora Go com experiência em AWS."
		}, `"AWS"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tailored(t)
			tt.mutate(&c)

			err := DetectFabrication(base(t), injectedJob, c, tt.translation)
			if !errors.Is(err, ErrTermNotInResume) || !errors.Is(err, ErrFabrication) {
				t.Fatalf("error = %v, want ErrTermNotInResume (and ErrFabrication)", err)
			}
			if !strings.Contains(err.Error(), tt.wantInMsg) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantInMsg)
			}
		})
	}
}

func TestDetectFabrication_TranslationAllowsOrdinaryCapitalizedWords(t *testing.T) {
	// Translating to the job's language uses its words ("Engineer"); only
	// unmistakable technical terms (acronyms, Node.js, C#...) are checked.
	c := tailored(t)
	c.Headline = "Backend Engineer"
	job := "We are hiring a Backend Engineer to build Go services."

	if err := DetectFabrication(base(t), job, c, Translated); err != nil {
		t.Fatalf("translated words must pass, got:\n%v", err)
	}
}

func TestDetectFabrication_LinksAndEmails(t *testing.T) {
	tests := []struct {
		name      string
		summary   string
		wantInMsg string
	}{
		{"link from the job", "Go developer. Portfolio: https://jobs.example.com/apply", "https://jobs.example.com/apply"},
		{"any other link", "Go developer, see www.evil.example/cv", "www.evil.example/cv"},
		{"e-mail that is not the person's", "Go developer, write to hr@jobs.example.com.", "hr@jobs.example.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tailored(t)
			c.Summary = tt.summary

			err := DetectFabrication(base(t), injectedJob, c, SameLanguage)
			if !errors.Is(err, ErrLinkNotInResume) || !errors.Is(err, ErrFabrication) {
				t.Fatalf("error = %v, want ErrLinkNotInResume (and ErrFabrication)", err)
			}
			if !strings.Contains(err.Error(), tt.wantInMsg) {
				t.Errorf("error = %q, want it to mention %q", err, tt.wantInMsg)
			}
		})
	}
}

func TestDetectFabrication_ThePersonsOwnEmailIsFine(t *testing.T) {
	c := tailored(t)
	c.Summary = "Go developer. Reach me at ada@example.com."

	if err := DetectFabrication(base(t), injectedJob, c, SameLanguage); err != nil {
		t.Fatalf("the resume's own e-mail must pass, got:\n%v", err)
	}
}

func TestDetectFabrication_OrdinaryWordsFromTheJobTitlePass(t *testing.T) {
	// Job titles capitalize ordinary words ("Back-end"); used in a sentence
	// they are written in lower case, which tells them apart from names
	// such as Kotlin. (Real case: an Estapar job, tailored by Claude Haiku.)
	c := tailored(t)
	c.Summary = "Go developer who wants to work on back-end development."
	job := "Desenvolvedor(a) Back-end Java Jr\nBuscamos pessoa para atuar com Java."

	if err := DetectFabrication(base(t), job, c, SameLanguage); err != nil {
		t.Fatalf("ordinary words in lower case must pass, got:\n%v", err)
	}
}
