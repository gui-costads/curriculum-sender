package application

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/infrastructure/memory"
)

// --- hand-written fakes of the ports ---

type fakeJobs struct {
	byURL  map[string]job.Posting
	saved  []job.Posting
	listed []job.Posting // what List returns
}

func (f *fakeJobs) FindByURL(_ context.Context, u job.URL) (job.Posting, error) {
	if p, ok := f.byURL[u.String()]; ok {
		return p, nil
	}
	return job.Posting{}, job.ErrNotFound
}

func (f *fakeJobs) FindByID(_ context.Context, id job.ID) (job.Posting, error) {
	for _, p := range f.byURL {
		if p.ID() == id {
			return p, nil
		}
	}
	return job.Posting{}, job.ErrNotFound
}

func (f *fakeJobs) List(_ context.Context) ([]job.Posting, error) { return f.listed, nil }

func (f *fakeJobs) Save(_ context.Context, p job.Posting) error {
	f.saved = append(f.saved, p)
	return nil
}

type fakeFetcher struct {
	text  string
	err   error
	calls int
}

func (f *fakeFetcher) Fetch(_ context.Context, _ job.URL) (job.Description, error) {
	f.calls++
	if f.err != nil {
		return job.Description{}, f.err
	}
	return job.NewDescription(f.text)
}

// fakeTailor returns its results in order, one per call, and records the
// requests it received.
type fakeTailor struct {
	results  []tailoring.Result
	err      error
	requests []tailoring.Request
}

func (f *fakeTailor) Tailor(_ context.Context, req tailoring.Request) (tailoring.Result, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return tailoring.Result{}, f.err
	}
	r := f.results[0]
	if len(f.results) > 1 {
		f.results = f.results[1:]
	}
	return r, nil
}

type fakeTailored struct {
	saved     []tailoring.TailoredResume
	listedFor []job.ID // postings passed to ListByPosting
}

func (f *fakeTailored) Save(_ context.Context, t tailoring.TailoredResume) error {
	f.saved = append(f.saved, t)
	return nil
}

func (f *fakeTailored) ListByPosting(_ context.Context, id job.ID) ([]tailoring.TailoredResume, error) {
	f.listedFor = append(f.listedFor, id)
	return f.saved, nil
}

// --- fixtures ---

const jobURL = "https://jobs.example.com/42?utm_source=x"

func baseResume() resume.Resume {
	return resume.Resume{
		Name:   "Ada",
		Skills: []string{"Go", "PostgreSQL"},
		Experiences: []resume.Experience{{
			Company: "Acme", Role: "Developer",
			Period:     resume.Period{Start: mustYearMonth("2022-01")},
			Highlights: []string{"Built the billing API in Go"},
		}},
	}
}

func mustYearMonth(s string) resume.YearMonth {
	ym, err := resume.ParseYearMonth(s)
	if err != nil {
		panic(err)
	}
	return ym
}

// honest is a valid tailoring of baseResume.
func honest() tailoring.Result {
	return tailoring.Result{
		Content: tailoring.Content{
			Name:     "Ada",
			Headline: "Go Developer",
			Skills:   []string{"Go"},
			Experiences: []tailoring.Experience{{
				Company: "Acme", Role: "Developer",
				Period:     resume.Period{Start: mustYearMonth("2022-01")},
				Highlights: []tailoring.Highlight{{Text: "Built a billing API in Go", Source: 0}},
			}},
		},
		JobTitle: "Go Developer", Company: "Example Inc",
		JobLanguage: "en", ResumeLanguage: "en",
	}
}

// fabricated adds a skill the Owner never wrote.
func fabricated() tailoring.Result {
	r := honest()
	r.Content.Skills = append(r.Content.Skills, "Rust")
	return r
}

type deps struct {
	jobs     *fakeJobs
	fetcher  *fakeFetcher
	tailor   *fakeTailor
	tailored *fakeTailored
	resumes  *memory.ResumeRepository
}

func newTailoringService(t *testing.T, withResume bool, results ...tailoring.Result) (*TailoringService, *deps) {
	t.Helper()
	d := &deps{
		jobs:     &fakeJobs{byURL: map[string]job.Posting{}},
		fetcher:  &fakeFetcher{text: "Fetched job: Go developer wanted."},
		tailor:   &fakeTailor{results: results},
		tailored: &fakeTailored{},
		resumes:  memory.NewResumeRepository(),
	}
	if withResume {
		v, err := resume.FirstVersion(baseResume(), fixedNow)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.resumes.Save(context.Background(), v); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewTailoringService(d.resumes, d.jobs, d.fetcher, d.tailor, d.tailored, func() time.Time { return fixedNow })
	return svc, d
}

func (d *deps) assertNothingSaved(t *testing.T) {
	t.Helper()
	if len(d.jobs.saved) != 0 || len(d.tailored.saved) != 0 {
		t.Errorf("saved %d postings and %d tailored resumes, want nothing saved", len(d.jobs.saved), len(d.tailored.saved))
	}
}

// --- tests ---

func TestTailorResumeForJob_WithPastedText(t *testing.T) {
	svc, d := newTailoringService(t, true, honest())

	out, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "  Pasted: Go developer wanted.  "})
	if err != nil {
		t.Fatalf("TailorResumeForJob: %v", err)
	}

	if d.fetcher.calls != 0 {
		t.Errorf("fetcher called %d times, want 0 when the text is pasted", d.fetcher.calls)
	}
	if got := d.tailor.requests[0].Job.String(); got != "Pasted: Go developer wanted." {
		t.Errorf("tailor got job %q", got)
	}
	if d.tailor.requests[0].Resume.Name != "Ada" {
		t.Errorf("tailor did not get the active ResumeVersion")
	}
	if d.tailor.requests[0].Violations != nil {
		t.Errorf("first attempt has violations: %v", d.tailor.requests[0].Violations)
	}

	p := out.Posting
	if p.URL().String() != "https://jobs.example.com/42" || p.Title() != "Go Developer" || p.Company() != "Example Inc" {
		t.Errorf("posting = (%s, %q, %q)", p.URL(), p.Title(), p.Company())
	}
	if len(d.jobs.saved) != 1 || d.jobs.saved[0].ID() != p.ID() {
		t.Errorf("new posting not saved: %v", d.jobs.saved)
	}
	tr := out.Tailored
	if len(d.tailored.saved) != 1 || d.tailored.saved[0].ID() != tr.ID() {
		t.Fatalf("tailored resume not saved")
	}
	if tr.PostingID() != p.ID() || tr.ResumeVersion() != 1 || tr.JobDescription().String() != "Pasted: Go developer wanted." {
		t.Errorf("tailored = (%s, %d, %q)", tr.PostingID(), tr.ResumeVersion(), tr.JobDescription())
	}
	if !tr.CreatedAt().Equal(fixedNow) {
		t.Errorf("CreatedAt = %v, want %v", tr.CreatedAt(), fixedNow)
	}
}

func TestTailorResumeForJob_FetchesWhenNoTextIsPasted(t *testing.T) {
	svc, d := newTailoringService(t, true, honest())

	out, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL})
	if err != nil {
		t.Fatalf("TailorResumeForJob: %v", err)
	}
	if d.fetcher.calls != 1 {
		t.Errorf("fetcher called %d times, want 1", d.fetcher.calls)
	}
	if got := out.Tailored.JobDescription().String(); got != "Fetched job: Go developer wanted." {
		t.Errorf("JobDescription = %q", got)
	}
}

func TestTailorResumeForJob_ReusesExistingPosting(t *testing.T) {
	svc, d := newTailoringService(t, true, honest())
	u, _ := job.ParseURL(jobURL)
	existing := job.NewPosting(u, "Original title", "Original company", fixedNow.Add(-time.Hour))
	d.jobs.byURL[u.String()] = existing

	out, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text"})
	if err != nil {
		t.Fatalf("TailorResumeForJob: %v", err)
	}
	if out.Posting.ID() != existing.ID() || out.Posting.Title() != "Original title" {
		t.Errorf("posting = (%s, %q), want the existing one unchanged", out.Posting.ID(), out.Posting.Title())
	}
	if len(d.jobs.saved) != 0 {
		t.Errorf("existing posting saved again")
	}
	if out.Tailored.PostingID() != existing.ID() {
		t.Errorf("tailored resume does not reference the existing posting")
	}
}

func TestTailorResumeForJob_RetriesOnceWithTheViolations(t *testing.T) {
	svc, d := newTailoringService(t, true, fabricated(), honest())

	_, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text"})
	if err != nil {
		t.Fatalf("TailorResumeForJob: %v", err)
	}
	if len(d.tailor.requests) != 2 {
		t.Fatalf("tailor called %d times, want 2", len(d.tailor.requests))
	}
	if v := d.tailor.requests[1].Violations; !errors.Is(v, tailoring.ErrSkillNotInResume) {
		t.Errorf("second attempt violations = %v, want the skill violation", v)
	}
	if len(d.tailored.saved) != 1 {
		t.Errorf("saved %d tailored resumes, want 1", len(d.tailored.saved))
	}
}

// The rejected attempt was paid for too: the saved usage counts both.
func TestTailorResumeForJob_UsageCountsEveryAttempt(t *testing.T) {
	first, second := fabricated(), honest()
	first.Usage = usage.Usage{Model: "claude-haiku-5-5", InputTokens: 1000, OutputTokens: 400, CostMicroUSD: 300, CostKnown: true}
	second.Usage = usage.Usage{Model: "claude-haiku-5-5", InputTokens: 1200, OutputTokens: 500, CostMicroUSD: 370, CostKnown: true}
	svc, d := newTailoringService(t, true, first, second)

	out, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text"})
	if err != nil {
		t.Fatal(err)
	}

	want := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 2200, OutputTokens: 900, CostMicroUSD: 670, CostKnown: true}
	if got, _ := out.Tailored.Usage(); got != want {
		t.Errorf("usage = %+v, want %+v", got, want)
	}
	if got, _ := d.tailored.saved[0].Usage(); got != want {
		t.Errorf("saved usage = %+v, want %+v", got, want)
	}
}

func TestTailorResumeForJob_FabricationTwiceSavesNothing(t *testing.T) {
	svc, d := newTailoringService(t, true, fabricated(), fabricated())

	_, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text"})
	if !errors.Is(err, tailoring.ErrFabrication) {
		t.Fatalf("err = %v, want ErrFabrication", err)
	}
	if len(d.tailor.requests) != 2 {
		t.Errorf("tailor called %d times, want exactly 2 (one new attempt)", len(d.tailor.requests))
	}
	d.assertNothingSaved(t)
}

func TestTailorResumeForJob_Failures(t *testing.T) {
	tests := []struct {
		name       string
		input      TailorInput
		withResume bool
		setup      func(*deps)
		wantErr    error
	}{
		{"invalid URL", TailorInput{URL: "ftp://x"}, true, nil, job.ErrInvalid},
		{"unreadable job", TailorInput{URL: jobURL}, true,
			func(d *deps) { d.fetcher.err = job.ErrUnreadable }, job.ErrUnreadable},
		{"blank pasted text falls back to the link", TailorInput{URL: jobURL, Description: "   "}, true,
			func(d *deps) { d.fetcher.err = job.ErrUnreadable }, job.ErrUnreadable},
		{"no resume yet", TailorInput{URL: jobURL, Description: "text"}, false, nil, resume.ErrNotFound},
		{"tailor failed is not retried", TailorInput{URL: jobURL, Description: "text"}, true,
			func(d *deps) { d.tailor.err = tailoring.ErrTailorFailed }, tailoring.ErrTailorFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newTailoringService(t, tt.withResume, honest())
			if tt.setup != nil {
				tt.setup(d)
			}
			_, err := svc.TailorResumeForJob(context.Background(), tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(d.tailor.requests) > 1 {
				t.Errorf("tailor called %d times", len(d.tailor.requests))
			}
			d.assertNothingSaved(t)
		})
	}
}

// The Owner's answers reach every attempt and stay with the result.
func TestTailorResumeForJob_WithGuidance(t *testing.T) {
	svc, d := newTailoringService(t, true, fabricated(), honest())
	g := []tailoring.Guidance{{Question: "What should stand out?", Answer: "The billing API."}}

	out, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text", Guidance: g})
	if err != nil {
		t.Fatal(err)
	}
	for i, req := range d.tailor.requests {
		if !reflect.DeepEqual(req.Guidance, g) {
			t.Errorf("attempt %d got guidance %+v", i+1, req.Guidance)
		}
	}
	if !reflect.DeepEqual(out.Tailored.Guidance(), g) {
		t.Errorf("saved guidance = %+v", out.Tailored.Guidance())
	}
}

func TestTailorResumeForJob_InvalidGuidanceCostsNothing(t *testing.T) {
	svc, d := newTailoringService(t, true, honest())

	_, err := svc.TailorResumeForJob(context.Background(), TailorInput{URL: jobURL, Description: "text", Guidance: []tailoring.Guidance{{Question: "x"}}})
	if !errors.Is(err, tailoring.ErrInvalidGuidance) || len(d.tailor.requests) != 0 {
		t.Errorf("err = %v with %d calls, want ErrInvalidGuidance and no call", err, len(d.tailor.requests))
	}
}
