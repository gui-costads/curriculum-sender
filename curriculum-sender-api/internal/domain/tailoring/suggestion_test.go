package tailoring

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

func suggestionBase(t *testing.T) resume.Resume {
	t.Helper()
	start, err := resume.ParseYearMonth("2025-07")
	if err != nil {
		t.Fatal(err)
	}
	return resume.Resume{
		Name:   "Ada",
		Skills: []string{"Java", "Code Review"},
		Experiences: []resume.Experience{{
			Company: "Acme", Role: "Dev", Period: resume.Period{Start: start},
			Highlights: []string{"Aumentei a cobertura para 70%"},
		}},
	}
}

func TestReviewProposal_KeepsWhatTheOwnerSaid(t *testing.T) {
	base := suggestionBase(t)
	msgs := turns("Uso o claude code para programar na Acme.")

	got := ReviewProposal(base, msgs, Proposal{
		Skills:     []string{" Claude Code "},
		Highlights: []ProposedHighlight{{Experience: 0, Text: "Programei com o Claude Code, com revisão do código gerado."}},
	})

	want := []Suggestion{
		{Text: "Claude Code"},
		{Text: "Programei com o Claude Code, com revisão do código gerado.", Experience: &resume.ExperienceRef{
			Company: "Acme", Role: "Dev", Start: base.Experiences[0].Period.Start}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// Only the Owner's own messages (and the base) count: neither the job nor
// what Claude wrote before may slip a fact in unmarked.
func TestReviewProposal_MarksWhatTheOwnerDidNotSay(t *testing.T) {
	msgs := turns("Uso o Claude.", "Você também usa Kubernetes e reduziu 40% do tempo?", "Quero acrescentar.")

	got := ReviewProposal(suggestionBase(t), msgs, Proposal{
		Skills: []string{"Claude", "Kubernetes", "aws"},
		Highlights: []ProposedHighlight{
			{Experience: 0, Text: "Usei Claude e Kubernetes, reduzindo 40% do tempo, com GitLab e cobertura de 70%."},
		},
	})

	want := [][]string{nil, {"Kubernetes"}, {"aws"}, {"Kubernetes", "40", "GitLab"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if !reflect.DeepEqual(got[i].Unstated, want[i]) {
			t.Errorf("%q: unstated = %q, want %q", got[i].Text, got[i].Unstated, want[i])
		}
	}
}

func TestReviewProposal_DropsWhatCannotBeAdded(t *testing.T) {
	got := ReviewProposal(suggestionBase(t), turns("oi"), Proposal{
		Skills: []string{"", "java", "oi", "OI", strings.Repeat("a", resume.MaxAddedSkill+1)},
		Highlights: []ProposedHighlight{
			{Experience: 1, Text: "oi"}, {Experience: -1, Text: "oi"}, {Experience: 0, Text: " "},
			{Experience: 0, Text: "aumentei a cobertura para 70%"},
			{Experience: 0, Text: strings.Repeat("a", resume.MaxAddedHighlight+1)},
		},
	})
	if len(got) != 1 || got[0].Text != "oi" {
		t.Errorf("got %+v, want only the skill \"oi\"", got)
	}
}

func TestReviewProposal_IsLimited(t *testing.T) {
	var p Proposal
	for i := range MaxSuggestions + 3 {
		p.Skills = append(p.Skills, strings.Repeat("a", i+1))
	}
	if got := ReviewProposal(suggestionBase(t), turns("oi"), p); len(got) != MaxSuggestions {
		t.Errorf("got %d suggestions, want %d", len(got), MaxSuggestions)
	}
}
