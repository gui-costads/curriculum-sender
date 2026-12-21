package tailoring

import (
	"reflect"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

// Coverage tells the Owner how the tailored resume answers the job's terms,
// and which of them the base resume does not have at all: what could be
// added to the base, if it is true. It never changes a resume.
func TestNewCoverage(t *testing.T) {
	b := base(t) // skills: Go, Golang, PostgreSQL, Kubernetes
	tailored := Content{
		Name:     b.Name,
		Headline: "Desenvolvedora Go",
		Skills:   []string{"Go"},
	}

	tests := []struct {
		name string
		job  string
		want Coverage
	}{
		{
			name: "splits the job's terms by where they are",
			job:  "Buscamos alguém com Go, PostgreSQL e AWS. Desejável conhecer Kotlin.",
			want: Coverage{
				Used:    []string{"Go"},
				Unused:  []string{"PostgreSQL"},
				Missing: []string{"AWS"},
				Unsure:  []string{"Kotlin"},
			},
		},
		{
			// Capitalized because it starts the sentence, not because it is a name.
			name: "ignores the first word of a sentence or list item",
			job:  "Requisitos:\n- Conhecimento em AWS\nDiferencial ter Kotlin.",
			want: Coverage{Missing: []string{"AWS"}, Unsure: []string{"Kotlin"}},
		},
		{
			name: "matches without case, keeping the job's first spelling",
			job:  "Stack com postgresql, KUBERNETES e Kubernetes.",
			want: Coverage{Unused: []string{"KUBERNETES"}},
		},
		{
			name: "puts what the job repeats first",
			job:  "Usamos S3 e AWS. Tudo roda na AWS, com AWS Lambda e S3.",
			want: Coverage{Missing: []string{"AWS", "S3"}, Unsure: []string{"Lambda"}},
		},
		{
			// "Spring/Spring Boot" in a job: the parts are what the resume has.
			name: "a compound term counts when every part is there",
			job:  "Experiência com Go/Kubernetes e CI/CD.",
			want: Coverage{Unused: []string{"Go/Kubernetes"}, Missing: []string{"CI/CD"}},
		},
		{
			name: "a job with no terms has none",
			job:  "vaga para pessoa desenvolvedora.",
			want: Coverage{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewCoverage(tt.job, b, tailored, IgnoredTerms{})
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewCoverage =\n %+v\nwant\n %+v", got, tt.want)
			}
		})
	}
}

// A term the tailored resume writes anywhere counts as used: skills,
// headline, summary, highlights, roles.
func TestNewCoverage_ReadsEveryTailoredText(t *testing.T) {
	b := resume.Resume{
		Name:   "Ada",
		Skills: []string{"Docker", "Redis", "Kafka", "Terraform"},
	}
	tailored := Content{
		Headline:    "Engenheira Docker",
		Summary:     "Usa Redis no dia a dia.",
		Experiences: []Experience{{Role: "Dev Kafka", Highlights: []Highlight{{Text: "Automatizou com Terraform"}}}},
	}

	got := NewCoverage("Precisamos de Docker, Redis, Kafka e Terraform.", b, tailored, IgnoredTerms{})

	want := Coverage{Used: []string{"Docker", "Redis", "Kafka", "Terraform"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NewCoverage = %+v, want %+v", got, want)
	}
}
