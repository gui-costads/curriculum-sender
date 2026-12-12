package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
)

type resumeHandlers struct {
	svc *application.ResumeService
}

// versionResponse is the body of PUT and GET /api/resume.
type versionResponse struct {
	Version   int             `json:"version"`
	CreatedAt time.Time       `json:"createdAt"`
	Resume    json.RawMessage `json:"resume"` // already encoded by resumejson
}

func (h resumeHandlers) put(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}

	content, err := resumejson.Unmarshal(body)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	v, err := h.svc.SaveResume(r.Context(), content)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeVersion(w, v)
}

func (h resumeHandlers) get(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetResume(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeVersion(w, v)
}

func writeVersion(w http.ResponseWriter, v resume.Version) {
	doc, err := resumejson.Marshal(v.Content())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, versionResponse{
		Version:   v.Number(),
		CreatedAt: v.CreatedAt(),
		Resume:    doc,
	})
}
