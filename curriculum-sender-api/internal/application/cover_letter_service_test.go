package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
)

type fakeWriter struct {
	results  []tailoring.LetterResult
	err      error
	requests []tailoring.LetterRequest
}

func (f *fakeWriter) WriteCoverLetter(_ context.Context, req tailoring.LetterRequest) (tailoring.LetterResult, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return tailoring.LetterResult{}, f.err
	}
	r := f.results[0]
	if len(f.results) > 1 {
		f.results = f.results[1:]
	}
	return r, nil
}

type fakeLetters struct{ saved []tailoring.CoverLetter }

func (f *fakeLetters) Save(_ context.Context, c tailoring.CoverLetter) error {
	f.saved = append(f.saved, c)
	return nil
}

func (f *fakeLetters) LatestByTailoredResumes(_ context.Context, ids []tailoring.ID) (map[tailoring.ID]tailoring.CoverLetter, error) {
	out := map[tailoring.ID]tailoring.CoverLetter{}
	for _, c := range f.saved {
		out[c.TailoredResumeID()] = c
	}
	return out, nil
}

const tailoredID = "6f1c3e1a-0000-4000-8000-0000000000b1"

var letterNow = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

type letterSetup struct {
	svc     *CoverLetterService
	writer  *fakeWriter
	letters *fakeLetters
	posting job.Posting
}

func newLetterSetup(t *testing.T, results ...tailoring.LetterResult) letterSetup {
	t.Helper()
	ctx := context.Background()
	resumes := memory.NewResumeRepository()
	v, err := resume.FirstVersion(baseResume(), letterNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := resumes.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	u, err := job.ParseURL(jobURL)
	if err != nil {
		t.Fatal(err)
	}
	posting := job.NewPosting(u, "Go Developer", "Example Inc", letterNow)
	tr, err := tailoring.RestoreTailoredResume(tailoredID, string(posting.ID()), v.Number(), "Hiring a Go developer.", honest().Content, letterNow)
	if err != nil {
		t.Fatal(err)
	}
	writer := &fakeWriter{results: results}
	letters := &fakeLetters{}
	svc := NewCoverLetterService(
		&fakeJobs{byURL: map[string]job.Posting{u.String(): posting}},
		&fakeTailored{saved: []tailoring.TailoredResume{tr}},
		resumes, writer, letters, func() time.Time { return letterNow },
	)
	return letterSetup{svc: svc, writer: writer, letters: letters, posting: posting}
}

func honestLetter(cost int64) tailoring.LetterResult {
	return tailoring.LetterResult{
		Paragraphs: []tailoring.Paragraph{
			{Text: "I am applying for the Go Developer position at Example Inc."},
			{Text: "At Acme I built the billing API in Go.", Sources: []tailoring.HighlightRef{{Experience: 0, Highlight: 0}}},
		},
		JobLanguage: "en", ResumeLanguage: "en",
		Usage: usage.Usage{Model: "claude-haiku-5-5", InputTokens: 1000, OutputTokens: 300, CostMicroUSD: cost, CostKnown: true},
	}
}

func inventedLetter() tailoring.LetterResult {
	r := honestLetter(250)
	r.Paragraphs[1].Text = "At Acme I mentored 5 developers." // 5 is in no source
	return r
}

func TestWriteCoverLetter_SavesTheLetter(t *testing.T) {
	s := newLetterSetup(t, honestLetter(250))

	got, err := s.svc.WriteCoverLetter(context.Background(), string(s.posting.ID()), tailoredID)
	if err != nil {
		t.Fatalf("WriteCoverLetter: %v", err)
	}
	if len(s.letters.saved) != 1 || s.letters.saved[0].ID() != got.ID() || got.TailoredResumeID() != tailoredID {
		t.Errorf("saved %+v, returned %+v", s.letters.saved, got)
	}
	req := s.writer.requests[0]
	if req.Resume.Name != "Ada" || req.Job.String() != "Hiring a Go developer." || req.JobTitle != "Go Developer" || req.Company != "Example Inc" || req.Violations != nil {
		t.Errorf("request = %+v", req)
	}
	if !got.CreatedAt().Equal(letterNow) {
		t.Errorf("CreatedAt = %v", got.CreatedAt())
	}
}

func TestWriteCoverLetter_RetriesOnceWithTheViolations(t *testing.T) {
	s := newLetterSetup(t, inventedLetter(), honestLetter(300))

	got, err := s.svc.WriteCoverLetter(context.Background(), string(s.posting.ID()), tailoredID)
	if err != nil {
		t.Fatalf("WriteCoverLetter: %v", err)
	}
	if len(s.writer.requests) != 2 || !errors.Is(s.writer.requests[1].Violations, tailoring.ErrNumberNotInSource) {
		t.Fatalf("requests = %+v, want a second one with the violations", s.writer.requests)
	}
	// Both attempts were paid for.
	if u, _ := got.Usage(); u.CostMicroUSD != 550 || u.InputTokens != 2000 {
		t.Errorf("usage = %+v, want both attempts summed", u)
	}
}

func TestWriteCoverLetter_FabricationTwiceSavesNothing(t *testing.T) {
	s := newLetterSetup(t, inventedLetter(), inventedLetter())

	_, err := s.svc.WriteCoverLetter(context.Background(), string(s.posting.ID()), tailoredID)
	if !errors.Is(err, tailoring.ErrFabrication) || len(s.writer.requests) != 2 || len(s.letters.saved) != 0 {
		t.Errorf("err = %v, %d requests, %d saved; want Fabrication after 2, nothing saved", err, len(s.writer.requests), len(s.letters.saved))
	}
}

func TestWriteCoverLetter_NotFound(t *testing.T) {
	s := newLetterSetup(t, honestLetter(250))
	tests := []struct {
		name, posting, tailored string
		want                    error
	}{
		{"malformed posting id", "not-a-uuid", tailoredID, job.ErrNotFound},
		{"unknown posting", "6f1c3e1a-0000-4000-8000-0000000000ff", tailoredID, job.ErrNotFound},
		{"tailored resume of no such id", string(s.posting.ID()), "6f1c3e1a-0000-4000-8000-0000000000fe", tailoring.ErrNotFound},
		{"malformed tailored id", string(s.posting.ID()), "x", tailoring.ErrNotFound},
	}
	for _, tt := range tests {
		if _, err := s.svc.WriteCoverLetter(context.Background(), tt.posting, tt.tailored); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
	if len(s.writer.requests) != 0 {
		t.Errorf("Claude was called %d times for nothing", len(s.writer.requests))
	}
}

func TestWriteCoverLetter_WriterErrorPassesThrough(t *testing.T) {
	s := newLetterSetup(t)
	s.writer.err = tailoring.ErrLetterFailed

	if _, err := s.svc.WriteCoverLetter(context.Background(), string(s.posting.ID()), tailoredID); !errors.Is(err, tailoring.ErrLetterFailed) || len(s.letters.saved) != 0 {
		t.Errorf("err = %v, saved %d; want ErrLetterFailed and nothing saved", err, len(s.letters.saved))
	}
}
