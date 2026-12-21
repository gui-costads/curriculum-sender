//go:build llm

package llm

// This test calls the real Claude API and costs tokens (cents per run), so it
// has its own build tag and only runs when asked:
//
//	sh scripts/test.sh llm
//
// It checks the whole chain against the real model: the request is accepted
// (schema, beta, parameters), the answer parses, and it passes the domain's
// fabrication check for a simple resume.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

func TestClaude_TailorsWithoutFabrication(t *testing.T) {
	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = DefaultModel
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	req := sampleRequest(t)
	result, err := New(model).Tailor(ctx, req)
	if err != nil {
		t.Fatalf("Tailor: %v", err)
	}
	t.Logf("result: %+v", result)

	if err := tailoring.DetectFabrication(req.Resume, req.Job.String(), result.Content, result.Translation()); err != nil {
		t.Errorf("Claude's answer has fabrication:\n%v", err)
	}
}

func TestClaude_ConvertsATextResume(t *testing.T) {
	model := os.Getenv("ANTHROPIC_MODEL")
	if model == "" {
		model = DefaultModel
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	text := "Ada Lovelace\nada@example.com\n\nExperience\nAcme — Backend Developer (Jan 2022 – present)\n" +
		"- Built the billing API in Go\n- Cut report time by 40% with PostgreSQL views\n\nSkills: Go, PostgreSQL"
	draft, _, err := New(model).Convert(ctx, []resume.Document{{Name: "cv.docx", Kind: resume.PlainText, Data: []byte(text)}})
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	t.Logf("draft: %+v", draft)

	if draft.Name != "Ada Lovelace" || len(draft.Experiences) != 1 || !draft.Experiences[0].Period.IsCurrent() {
		t.Errorf("draft = %+v, want Ada with one current experience", draft)
	}
	if err := draft.Validate(); err != nil {
		t.Errorf("draft has problems: %v", err)
	}
}
