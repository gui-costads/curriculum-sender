package application

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// Import limits: a resume is a few pages; these leave room for a long one
// while keeping one request (and one call to Claude) bounded.
const (
	maxImportFiles     = 5
	maxImportFileBytes = 10 << 20 // 10 MiB
)

// ImportService implements the ImportResume use case. It saves nothing.
type ImportService struct {
	convert resume.Converter
	// docxText extracts the text of a .docx. A function instead of a
	// one-method interface: simpler to pass (docx.Text) and to fake.
	docxText func(data []byte) (string, error)
	usages   ImportUsages
	now      func() time.Time
}

// ImportUsages keeps what each import cost. The import saves no resume, but
// it was paid for, so it counts in the month's total.
type ImportUsages interface {
	SaveImport(ctx context.Context, u usage.Usage, at time.Time) error
}

func NewImportService(convert resume.Converter, docxText func([]byte) (string, error), usages ImportUsages, now func() time.Time) *ImportService {
	return &ImportService{convert: convert, docxText: docxText, usages: usages, now: now}
}

// UploadedFile is one file sent by the Owner.
type UploadedFile struct {
	Name string
	Data []byte
}

// ImportResult is the ResumeDraft plus what it still lacks to be saved
// (resume.Resume.Validate). Problems do not stop the import: the Owner fixes
// them while reviewing the draft, before PUT /api/resume.
type ImportResult struct {
	Draft    resume.Resume
	Problems error
	Usage    usage.Usage // what the conversion cost; zero if unknown
}

// ImportResume turns 1..N PDF/DOCX files into a single ResumeDraft.
func (s *ImportService) ImportResume(ctx context.Context, files []UploadedFile) (ImportResult, error) {
	switch {
	case len(files) == 0:
		return ImportResult{}, resume.ErrNoFiles
	case len(files) > maxImportFiles:
		return ImportResult{}, fmt.Errorf("%w: at most %d per import", resume.ErrTooManyFiles, maxImportFiles)
	}

	docs := make([]resume.Document, 0, len(files))
	for _, f := range files {
		doc, err := s.document(f)
		if err != nil {
			return ImportResult{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		docs = append(docs, doc)
	}

	draft, spent, err := s.convert.Convert(ctx, docs)
	if err != nil {
		return ImportResult{}, err
	}
	if spent != (usage.Usage{}) {
		// Informative only: losing the numbers must not cost the Owner a
		// draft that was already paid for.
		if err := s.usages.SaveImport(ctx, spent, s.now().UTC()); err != nil {
			slog.WarnContext(ctx, "could not record the import usage", "err", err)
		}
	}
	return ImportResult{Draft: draft, Problems: draft.Validate(), Usage: spent}, nil
}

// document identifies a file by its first bytes ("magic number"), not by its
// name: a renamed file cannot fool the import, and a missing extension
// does not break it.
func (s *ImportService) document(f UploadedFile) (resume.Document, error) {
	if len(f.Data) > maxImportFileBytes {
		return resume.Document{}, fmt.Errorf("%w: at most %d MiB", resume.ErrFileTooLarge, maxImportFileBytes>>20)
	}
	switch {
	case bytes.HasPrefix(f.Data, []byte("%PDF-")):
		// Claude reads PDFs natively (text and layout), so it goes as is.
		return resume.Document{Name: f.Name, Kind: resume.PDF, Data: f.Data}, nil
	case bytes.HasPrefix(f.Data, []byte("PK\x03\x04")): // a zip: .docx
		text, err := s.docxText(f.Data)
		if err != nil {
			return resume.Document{}, fmt.Errorf("%w: %v", resume.ErrUnreadableFile, err)
		}
		if strings.TrimSpace(text) == "" {
			return resume.Document{}, fmt.Errorf("%w: no text found", resume.ErrUnreadableFile)
		}
		return resume.Document{Name: f.Name, Kind: resume.PlainText, Data: []byte(text)}, nil
	default:
		return resume.Document{}, resume.ErrUnsupportedFile
	}
}
