package application

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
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
	svc := NewJobService(jobs, &fakeTailored{}, memory.NewResumeRepository(), &fakeIgnored{})

	got, err := svc.ListJobPostings(context.Background())
	if err != nil || len(got) != 2 || got[0].ID() != jobs.listed[0].ID() {
		t.Errorf("ListJobPostings = %v, %v; want the repository's list as is", got, err)
	}
}

func TestGetJobPosting_WithItsTailoredResumes(t *testing.T) {
	p := postingFor(t, "https://jobs.example.com/1", fixedNow)
	tr, err := tailoring.RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", string(p.ID()), 1, "We use Go and AWS.", honest().Content, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	jobs := &fakeJobs{byURL: map[string]job.Posting{p.URL().String(): p}}
	tailored := &fakeTailored{saved: []tailoring.TailoredResume{tr}}
	svc := NewJobService(jobs, tailored, resumesWithVersion1(t), &fakeIgnored{})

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
	// Each tailored resume comes with its coverage, computed against the
	// ResumeVersion it was made from.
	want := tailoring.Coverage{Used: []string{"Go"}, Missing: []string{"AWS"}}
	if got := got.Coverage[tr.ID()]; !reflect.DeepEqual(got, want) {
		t.Errorf("coverage = %+v, want %+v", got, want)
	}
}

// A ResumeVersion is never deleted: if the one a tailored resume used is
// missing, the storage is broken, and the error says so.
func TestGetJobPosting_ResumeVersionMissing(t *testing.T) {
	p := postingFor(t, "https://jobs.example.com/1", fixedNow)
	tr, err := tailoring.RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", string(p.ID()), 7, "We use Go.", honest().Content, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	jobs := &fakeJobs{byURL: map[string]job.Posting{p.URL().String(): p}}
	svc := NewJobService(jobs, &fakeTailored{saved: []tailoring.TailoredResume{tr}}, resumesWithVersion1(t), &fakeIgnored{})

	if _, err := svc.GetJobPosting(context.Background(), string(p.ID())); !errors.Is(err, resume.ErrVersionNotFound) {
		t.Errorf("err = %v, want ErrVersionNotFound", err)
	}
}

func resumesWithVersion1(t *testing.T) *memory.ResumeRepository {
	t.Helper()
	repo := memory.NewResumeRepository()
	v, err := resume.FirstVersion(baseResume(), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(context.Background(), v); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestGetJobPosting_NotFound(t *testing.T) {
	tests := map[string]string{
		"unknown id":   string(job.NewID()),
		"invalid UUID": "42",
	}
	for name, id := range tests {
		t.Run(name, func(t *testing.T) {
			tailored := &fakeTailored{}
			svc := NewJobService(&fakeJobs{byURL: map[string]job.Posting{}}, tailored, memory.NewResumeRepository(), &fakeIgnored{})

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

// fakeIgnored keeps the ignored terms in memory.
type fakeIgnored struct {
	list tailoring.IgnoredTerms
	err  error
}

func (f *fakeIgnored) Get(context.Context) (tailoring.IgnoredTerms, error) { return f.list, f.err }
func (f *fakeIgnored) Save(_ context.Context, t tailoring.IgnoredTerms) error {
	f.list = t
	return f.err
}

// The coverage of the detail leaves out the terms the Owner ignored.
func TestGetJobPosting_CoverageWithoutIgnoredTerms(t *testing.T) {
	p := postingFor(t, "https://jobs.example.com/1", fixedNow)
	tr, err := tailoring.RestoreTailoredResume("6f1c3e1a-0000-4000-8000-000000000001", string(p.ID()), 1, "We use Go and AWS.", honest().Content, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	ignored, _ := tailoring.NewIgnoredTerms([]string{"aws"})
	jobs := &fakeJobs{byURL: map[string]job.Posting{p.URL().String(): p}}
	svc := NewJobService(jobs, &fakeTailored{saved: []tailoring.TailoredResume{tr}}, resumesWithVersion1(t), &fakeIgnored{list: ignored})

	got, err := svc.GetJobPosting(context.Background(), string(p.ID()))
	if err != nil {
		t.Fatal(err)
	}
	if want := (tailoring.Coverage{Used: []string{"Go"}}); !reflect.DeepEqual(got.Coverage[tr.ID()], want) {
		t.Errorf("coverage = %+v, want %+v", got.Coverage[tr.ID()], want)
	}
}

func TestSaveIgnoredTerms(t *testing.T) {
	repo := &fakeIgnored{}
	svc := NewJobService(&fakeJobs{}, &fakeTailored{}, memory.NewResumeRepository(), repo)

	saved, err := svc.SaveIgnoredTerms(context.Background(), []string{"Linkedin", " linkedin", "Estapar"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Estapar", "Linkedin"}
	if !reflect.DeepEqual(saved.Terms(), want) || !reflect.DeepEqual(repo.list.Terms(), want) {
		t.Errorf("saved %v, stored %v, want %v", saved.Terms(), repo.list.Terms(), want)
	}
	got, err := svc.IgnoredTerms(context.Background())
	if err != nil || !reflect.DeepEqual(got.Terms(), want) {
		t.Errorf("IgnoredTerms = %v, %v", got.Terms(), err)
	}
}

func TestSaveIgnoredTerms_InvalidIsNotStored(t *testing.T) {
	repo := &fakeIgnored{}
	svc := NewJobService(&fakeJobs{}, &fakeTailored{}, memory.NewResumeRepository(), repo)

	_, err := svc.SaveIgnoredTerms(context.Background(), []string{strings.Repeat("a", 101)})

	if !errors.Is(err, tailoring.ErrInvalidIgnoredTerms) || repo.list.Terms() != nil {
		t.Errorf("err = %v, stored %v; want ErrInvalidIgnoredTerms and nothing stored", err, repo.list.Terms())
	}
}
