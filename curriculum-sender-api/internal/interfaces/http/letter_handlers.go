package http

import (
	"context"
	"net/http"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// CoverLetterWriter is what the cover letter route needs (implemented by
// application.CoverLetterService).
type CoverLetterWriter interface {
	WriteCoverLetter(ctx context.Context, postingID, tailoredID string) (tailoring.CoverLetter, error)
}

type letterHandlers struct {
	writer CoverLetterWriter
}

type letterResponse struct {
	ID         string              `json:"id"`
	CreatedAt  time.Time           `json:"createdAt"`
	Paragraphs []paragraphResponse `json:"paragraphs"`
	Usage      *usageResponse      `json:"usage,omitempty"`
}

type paragraphResponse struct {
	Text    string                  `json:"text"`
	Sources []resumejson.SourceJSON `json:"sources"` // never null
}

// post writes a new cover letter. The request carries no data, but it must
// be JSON: readBody refuses forms and text/plain, which cross sites without
// a preflight (it costs money, so it gets the same locks as every write).
func (h letterHandlers) post(w http.ResponseWriter, r *http.Request) {
	if _, ok := readBody(w, r); !ok {
		return
	}
	letter, err := h.writer.WriteCoverLetter(r.Context(), r.PathValue("id"), r.PathValue("tailoredId"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		CoverLetter *letterResponse `json:"coverLetter"`
	}{toLetterResponse(letter)})
}

func toLetterResponse(c tailoring.CoverLetter) *letterResponse {
	ps := c.Paragraphs()
	out := &letterResponse{ID: string(c.ID()), CreatedAt: c.CreatedAt(), Paragraphs: make([]paragraphResponse, len(ps))}
	for i, p := range ps {
		sources := make([]resumejson.SourceJSON, len(p.Sources))
		for j, s := range p.Sources {
			sources[j] = resumejson.NewSource(s)
		}
		out.Paragraphs[i] = paragraphResponse{Text: p.Text, Sources: sources}
	}
	if u, ok := c.Usage(); ok {
		out.Usage = newUsageResponse(u)
	}
	return out
}
