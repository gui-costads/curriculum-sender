package llm

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
)

func sampleDocs() []resume.Document {
	return []resume.Document{
		{Name: "cv-en.pdf", Kind: resume.PDF, Data: []byte("%PDF-1.7 fake")},
		{Name: "cv-pt.docx", Kind: resume.PlainText, Data: []byte("Ada Lovelace\nAcme — Desenvolvedora")},
	}
}

func TestConvertContent_OneDocumentBlockPerFile(t *testing.T) {
	blocks := convertContent(sampleDocs())
	if len(blocks) != 3 {
		t.Fatalf("got %d blocks, want 2 documents + 1 instruction", len(blocks))
	}

	pdf := blocks[0].OfDocument
	if pdf == nil || pdf.Source.OfBase64 == nil {
		t.Fatalf("block 0 = %+v, want a base64 PDF document", blocks[0])
	}
	if pdf.Source.OfBase64.Data != base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 fake")) || pdf.Title.Value != "cv-en.pdf" {
		t.Errorf("PDF block = data %q, title %q", pdf.Source.OfBase64.Data, pdf.Title.Value)
	}

	text := blocks[1].OfDocument
	if text == nil || text.Source.OfText == nil {
		t.Fatalf("block 1 = %+v, want a plain-text document", blocks[1])
	}
	if text.Source.OfText.Data != "Ada Lovelace\nAcme — Desenvolvedora" || text.Title.Value != "cv-pt.docx" {
		t.Errorf("text block = data %q, title %q", text.Source.OfText.Data, text.Title.Value)
	}

	if blocks[2].OfText == nil || !strings.Contains(blocks[2].OfText.Text, "2 files") {
		t.Errorf("last block = %+v, want the instruction naming how many files", blocks[2])
	}
}

func TestParseDraft(t *testing.T) {
	got, err := parseDraft(`{"name": "Ada", "headline": "", "summary": "",
	  "contact": {"email": "", "phone": "", "location": "", "links": []}, "skills": ["Go"],
	  "experiences": [{"company": "Acme", "role": "Dev", "startDate": "2022-01", "endDate": null, "highlights": ["Built the API"]}],
	  "education": [], "certifications": [], "languages": []}`)
	if err != nil {
		t.Fatalf("parseDraft: %v", err)
	}
	if got.Name != "Ada" || got.Experiences[0].Highlights[0] != "Built the API" {
		t.Errorf("draft = %+v", got)
	}

	for name, text := range map[string]string{"not JSON": `{`, "bad date": `{"experiences": [{"startDate": "2022/01"}]}`} {
		if _, err := parseDraft(text); !errors.Is(err, resume.ErrConversionFailed) {
			t.Errorf("%s: err = %v, want ErrConversionFailed", name, err)
		}
	}
}
