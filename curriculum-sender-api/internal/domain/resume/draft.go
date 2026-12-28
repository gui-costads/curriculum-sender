package resume

import (
	"context"
	"errors"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// A ResumeDraft is a Resume the Owner has not confirmed yet: it comes from
// importing files and is never saved as is. The Owner reviews it and saves
// it with SaveResume, which creates the ResumeVersion — the base of every
// fabrication check, so an extraction mistake must not become a "fact".
// It is a plain Resume value: it may even be invalid (the review fixes it).

// DocumentKind says how a Document's Data must be read.
type DocumentKind int

const (
	PDF       DocumentKind = iota + 1 // Data is the PDF file, read by the converter natively
	PlainText                         // Data is UTF-8 text (e.g. extracted from a .docx)
)

// Document is one imported file, ready for the Converter.
type Document struct {
	Name string // the file name, to tell the documents apart
	Kind DocumentKind
	Data []byte
}

// Converter turns 1..N documents into a single ResumeDraft, merging the
// content of all of them. Implemented with Claude in infrastructure/llm.
type Converter interface {
	// The usage is what the conversion cost at the LLM (zero if
	// there was no answer), also when it returns an error.
	Convert(ctx context.Context, docs []Document) (Resume, usage.Usage, error)
}

// ErrInvalidImport matches every problem with the files sent for import.
var ErrInvalidImport = errors.New("invalid import")

var (
	ErrNoFiles         = importViolation("send at least one PDF or DOCX file")
	ErrTooManyFiles    = importViolation("too many files")
	ErrFileTooLarge    = importViolation("file is too large")
	ErrUnsupportedFile = importViolation("only PDF and DOCX files are accepted")
	ErrUnreadableFile  = importViolation("file could not be read")
)

// ErrConversionFailed means the Converter could not produce a draft
// (refusal, truncated or unparseable answer).
var ErrConversionFailed = errors.New("could not convert the files into a resume")
