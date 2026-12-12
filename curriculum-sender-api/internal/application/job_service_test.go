package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

func postingFor(t *testing.T, rawURL string, at time.Time) job.Posting {
	t.Helper()
	u, err := job.ParseURL(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return job.NewPosting(u, "Go Developer", "Example", at)
}

func TestListJobPostings(t *testing.T) {
	jobs := &fakeJobs{listed: []job.Posting{
		postingFor(t, "https://jobs.example.com/2", fixedNow),
		postingFor(t, "https://jobs.example.com/1", fixedNow.Add(-time.Hour)),
	}}
	svc := NewJobService(jobs, &fakeTailored{})

	got, err := svc.ListJobPostings(context.Background())
	if err != nil || len(got) != 2 || got[0].ID() != jobs.listed[0].ID() {
		t.Errorf("ListJobPostings = %v, %v; want the repository's list as is", got, err)
	}
}

func TestGetJobPosting_WithItsTailoredResumes(t *testing.T) {
	p := postingFor(t, "https://jobs.example.com/1", fixedNow)
	tr, err := tailoring.RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", string(p.ID()), 1, "Job text", honest().Content, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	jobs := &fakeJobs{byURL: map[string]job.Posting{p.URL().String(): p}}
	tailored := &fakeTailored{saved: []tailoring.TailoredResume{tr}}
	svc := NewJobService(jobs, tailored)

	// Upper case: the id is normalized before the lookup.
	got, err := svc.GetJobPosting(context.Background(), strings.ToUpper(string(p.ID())))
	if err != nil {
		t.Fatalf("GetJobPosting: %v", err)
	}
	if got.Posting.ID() != p.ID() || len(got.Tailored) != 1 || got.Tailored[0].ID() != tr.ID() {
		t.Errorf("detail = %+v", got)
	}
	if len(tailored.listedFor) != 1 || tailored.listedFor[0] != p.ID() {
		t.Errorf("ListByPosting called with %v, want [%s]", tailored.listedFor, p.ID())
	}
}

func TestGetJobPosting_NotFound(t *testing.T) {
	tests := map[string]string{
		"unknown id":   string(job.NewID()),
		"invalid UUID": "42",
	}
	for name, id := range tests {
		t.Run(name, func(t *testing.T) {
			tailored := &fakeTailored{}
			svc := NewJobService(&fakeJobs{byURL: map[string]job.Posting{}}, tailored)

			_, err := svc.GetJobPosting(context.Background(), id)
			if !errors.Is(err, job.ErrNotFound) {
				t.Errorf("err = %v, want ErrNotFound (a malformed id names no posting)", err)
			}
			if len(tailored.listedFor) != 0 {
				t.Errorf("tailored resumes were listed for a missing posting")
			}
		})
	}
}
