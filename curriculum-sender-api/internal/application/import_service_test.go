package application

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeConverter struct {
	draft resume.Resume
	used  usage.Usage
	err   error
	docs  []resume.Document
	calls int
}

func (f *fakeConverter) Convert(_ context.Context, docs []resume.Document) (resume.Resume, usage.Usage, error) {
	f.calls++
	f.docs = docs
	return f.draft, f.used, f.err
}

// fakeUsages records the imports' usage in memory.
type fakeUsages struct {
	saved []usage.Usage
	at    []time.Time
	err   error
}

func (f *fakeUsages) SaveImport(_ context.Context, u usage.Usage, at time.Time) error {
	f.saved = append(f.saved, u)
	f.at = append(f.at, at)
	return f.err
}

// The import saves no resume, but its usage is kept: it was paid for and
// counts in the month's total. The Owner also sees it right away.
func TestImportResume_RecordsUsage(t *testing.T) {
	used := usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 1500, CostMicroUSD: 1150, CostKnown: true}
	usages := &fakeUsages{}
	svc := NewImportService(&fakeConverter{draft: sampleResume("Ada"), used: used}, docxStub("", nil), usages, func() time.Time { return fixedNow })

	got, err := svc.ImportResume(context.Background(), []UploadedFile{{Name: "cv.pdf", Data: pdfBytes}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Usage != used {
		t.Errorf("result usage = %+v, want %+v", got.Usage, used)
	}
	if len(usages.saved) != 1 || usages.saved[0] != used || !usages.at[0].Equal(fixedNow) {
		t.Errorf("saved %+v at %v, want %+v at %v", usages.saved, usages.at, used, fixedNow)
	}
}

// Failing to store the numbers must not throw away a draft that was paid
// for: the Owner still gets it.
func TestImportResume_UsageNotSavedStillReturnsTheDraft(t *testing.T) {
	usages := &fakeUsages{err: errors.New("database down")}
	svc := NewImportService(&fakeConverter{draft: sampleResume("Ada")}, docxStub("", nil), usages, func() time.Time { return fixedNow })

	got, err := svc.ImportResume(context.Background(), []UploadedFile{{Name: "cv.pdf", Data: pdfBytes}})
	if err != nil || got.Draft.Name == "" {
		t.Errorf("got %+v, %v; want the draft and no error", got.Draft, err)
	}
}

var (
	pdfBytes  = []byte("%PDF-1.7\n...binary...")
	docxBytes = []byte("PK\x03\x04...zip...")
)

// docxStub stands in for docx.Text: a function, so the fake is one line.
func docxStub(text string, err error) func([]byte) (string, error) {
	return func([]byte) (string, error) { return text, err }
}

func TestImportResume_SendsEachFileAsItsKind(t *testing.T) {
	conv := &fakeConverter{draft: sampleResume("Ada")}
	svc := NewImportService(conv, docxStub("Ada Lovelace\nAcme", nil), &fakeUsages{}, time.Now)

	got, err := svc.ImportResume(context.Background(), []UploadedFile{
		{Name: "cv-en.pdf", Data: pdfBytes},
		{Name: "cv-pt.docx", Data: docxBytes},
	})
	if err != nil {
		t.Fatalf("ImportResume: %v", err)
	}
	want := []resume.Document{
		{Name: "cv-en.pdf", Kind: resume.PDF, Data: pdfBytes},
		{Name: "cv-pt.docx", Kind: resume.PlainText, Data: []byte("Ada Lovelace\nAcme")},
	}
	if len(conv.docs) != 2 {
		t.Fatalf("converter got %d documents, want 2", len(conv.docs))
	}
	for i, d := range conv.docs {
		if d.Name != want[i].Name || d.Kind != want[i].Kind || !bytes.Equal(d.Data, want[i].Data) {
			t.Errorf("document %d = {%s %d %q}, want {%s %d %q}", i, d.Name, d.Kind, d.Data, want[i].Name, want[i].Kind, want[i].Data)
		}
	}
	if got.Draft.Name != "Ada" || got.Problems != nil {
		t.Errorf("result = %+v, want the draft with no problems", got)
	}
}

// The file type comes from its content, not from its name.
func TestImportResume_DetectsTypeByContent(t *testing.T) {
	conv := &fakeConverter{draft: sampleResume("Ada")}
	svc := NewImportService(conv, docxStub("text", nil), &fakeUsages{}, time.Now)

	if _, err := svc.ImportResume(context.Background(), []UploadedFile{{Name: "no-extension", Data: pdfBytes}}); err != nil {
		t.Fatalf("PDF without extension: %v", err)
	}
	if conv.docs[0].Kind != resume.PDF {
		t.Errorf("kind = %d, want PDF", conv.docs[0].Kind)
	}

	_, err := svc.ImportResume(context.Background(), []UploadedFile{{Name: "fake.pdf", Data: []byte("just text")}})
	if !errors.Is(err, resume.ErrUnsupportedFile) || !strings.Contains(err.Error(), "fake.pdf") {
		t.Errorf("text renamed to .pdf: err = %v, want ErrUnsupportedFile naming the file", err)
	}
}

// An incomplete draft is still returned: the Owner fixes it in the review.
func TestImportResume_InvalidDraftComesWithProblems(t *testing.T) {
	conv := &fakeConverter{draft: resume.Resume{Skills: []string{"Go"}}} // no name, no experience
	svc := NewImportService(conv, docxStub("", nil), &fakeUsages{}, time.Now)

	got, err := svc.ImportResume(context.Background(), []UploadedFile{{Name: "cv.pdf", Data: pdfBytes}})
	if err != nil {
		t.Fatalf("ImportResume: %v", err)
	}
	if !errors.Is(got.Problems, resume.ErrNameRequired) || !errors.Is(got.Problems, resume.ErrNoExperienceOrEducation) {
		t.Errorf("problems = %v, want the validation errors", got.Problems)
	}
	if len(got.Draft.Skills) != 1 {
		t.Errorf("draft = %+v, want it returned as is", got.Draft)
	}
}

func TestImportResume_RejectsFiles(t *testing.T) {
	big := append(append([]byte{}, pdfBytes...), make([]byte, maxImportFileBytes)...)
	sixFiles := make([]UploadedFile, maxImportFiles+1)
	for i := range sixFiles {
		sixFiles[i] = UploadedFile{Name: "cv.pdf", Data: pdfBytes}
	}
	tests := []struct {
		name     string
		files    []UploadedFile
		docxText func([]byte) (string, error)
		wantErr  error
	}{
		{"no files", nil, nil, resume.ErrNoFiles},
		{"too many files", sixFiles, nil, resume.ErrTooManyFiles},
		{"file too large", []UploadedFile{{Name: "big.pdf", Data: big}}, nil, resume.ErrFileTooLarge},
		{"unsupported", []UploadedFile{{Name: "cv.txt", Data: []byte("plain")}}, nil, resume.ErrUnsupportedFile},
		{"broken docx", []UploadedFile{{Name: "cv.docx", Data: docxBytes}}, docxStub("", errors.New("not a zip")), resume.ErrUnreadableFile},
		{"empty docx", []UploadedFile{{Name: "cv.docx", Data: docxBytes}}, docxStub("  \n ", nil), resume.ErrUnreadableFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conv := &fakeConverter{}
			docxText := tt.docxText
			if docxText == nil {
				docxText = docxStub("text", nil)
			}
			_, err := NewImportService(conv, docxText, &fakeUsages{}, time.Now).ImportResume(context.Background(), tt.files)
			if !errors.Is(err, tt.wantErr) || !errors.Is(err, resume.ErrInvalidImport) {
				t.Errorf("err = %v, want %v (an ErrInvalidImport)", err, tt.wantErr)
			}
			if conv.calls != 0 {
				t.Errorf("converter called for invalid files")
			}
		})
	}
}

func TestImportResume_ConverterErrorPassesThrough(t *testing.T) {
	conv := &fakeConverter{err: resume.ErrConversionFailed}
	_, err := NewImportService(conv, docxStub("", nil), &fakeUsages{}, time.Now).ImportResume(context.Background(), []UploadedFile{{Name: "cv.pdf", Data: pdfBytes}})
	if !errors.Is(err, resume.ErrConversionFailed) {
		t.Errorf("err = %v, want ErrConversionFailed", err)
	}
}
