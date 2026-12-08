package tailoring

import (
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

func fixtures(t *testing.T) (job.Posting, resume.Version, job.Description) {
	t.Helper()
	u, err := job.ParseURL("https://jobs.example.com/42")
	if err != nil {
		t.Fatal(err)
	}
	posting := job.NewPosting(u, "Backend Developer", "Example", time.Now())
	version, err := resume.FirstVersion(base(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	desc, err := job.NewDescription("We are hiring a Go developer.")
	if err != nil {
		t.Fatal(err)
	}
	return posting, version, desc
}

func TestNewTailoredResume_KeepsWhatWasUsed(t *testing.T) {
	posting, version, desc := fixtures(t)
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	content := tailored(t)

	tr, err := NewTailoredResume(posting, version, desc, Result{Content: content, JobLanguage: "en", ResumeLanguage: "en"}, now)
	if err != nil {
		t.Fatalf("NewTailoredResume: %v", err)
	}
	if tr.ID() == "" {
		t.Error("ID is empty")
	}
	if tr.PostingID() != posting.ID() || tr.ResumeVersion() != version.Number() {
		t.Errorf("references = (%s, %d), want (%s, %d)", tr.PostingID(), tr.ResumeVersion(), posting.ID(), version.Number())
	}
	if tr.JobDescription() != desc {
		t.Errorf("JobDescription = %q, want the snapshot used", tr.JobDescription())
	}
	if !tr.CreatedAt().Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", tr.CreatedAt(), now)
	}
	if tr.Content().Headline != content.Headline {
		t.Errorf("Content not kept")
	}
}

func TestNewTailoredResume_RejectsFabrication(t *testing.T) {
	posting, version, desc := fixtures(t)
	content := tailored(t)
	content.Skills = append(content.Skills, "Rust") // not in the base

	_, err := NewTailoredResume(posting, version, desc, Result{Content: content}, time.Now())
	if !errors.Is(err, ErrFabrication) || !errors.Is(err, ErrSkillNotInResume) {
		t.Fatalf("err = %v, want ErrFabrication / ErrSkillNotInResume", err)
	}
}

// A role may only be translated when the job is in another language than the
// resume — and the languages reported by the LLM decide which case it is.
func TestNewTailoredResume_TranslationFollowsLanguages(t *testing.T) {
	tests := []struct {
		name                  string
		jobLang, resumeLang   string
		wantFabricationErrors bool
	}{
		{"different languages allow a translated role", "en", "pt", false},
		{"case and spaces do not matter", " EN", "pt ", false},
		{"same language keeps the role identical", "pt", "pt", true},
		{"unknown language is treated as the same", "", "pt", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			posting, version, desc := fixtures(t)
			content := tailored(t)
			content.Experiences[0].Role = "Backend Developer" // base: "Desenvolvedora Backend"

			_, err := NewTailoredResume(posting, version, desc,
				Result{Content: content, JobLanguage: tt.jobLang, ResumeLanguage: tt.resumeLang}, time.Now())
			if got := errors.Is(err, ErrFabrication); got != tt.wantFabricationErrors {
				t.Errorf("fabrication = %v (err %v), want %v", got, err, tt.wantFabricationErrors)
			}
		})
	}
}
