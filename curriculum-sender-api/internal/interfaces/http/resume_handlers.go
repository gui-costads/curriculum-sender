package http

import (
	"encoding/json"
	"net/http"
	"strconv"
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

// experienceRef names an experience in requests and responses.
type experienceRef struct {
	Company   string `json:"company"`
	Role      string `json:"role"`
	StartDate string `json:"startDate"`
}

// postAdditions serves POST /api/resume/additions: facts the Owner confirmed
// become a new version. Sending only the additions, not the whole resume,
// means an old page cannot overwrite what was edited since.
func (h resumeHandlers) postAdditions(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Skills     []string `json:"skills"`
		Highlights []struct {
			Text       string        `json:"text"`
			Experience experienceRef `json:"experience"`
		} `json:"highlights"`
	}
	if err := decodeStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, `request body must be {"skills": ["..."], "highlights": [{"text": "...", "experience": {"company", "role", "startDate"}}]}`, []string{err.Error()})
		return
	}
	a := resume.Additions{Skills: req.Skills}
	for _, hl := range req.Highlights {
		start, err := resume.ParseYearMonth(hl.Experience.StartDate)
		if err != nil {
			writeDomainError(w, err)
			return
		}
		a.Highlights = append(a.Highlights, resume.AddedHighlight{
			Experience: resume.ExperienceRef{Company: hl.Experience.Company, Role: hl.Experience.Role, Start: start},
			Text:       hl.Text,
		})
	}
	v, err := h.svc.AddToResume(r.Context(), a)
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

// getVersion serves GET /api/resume/versions/{number}: the version a
// TailoredResume was made from, which may no longer be the active one.
func (h resumeHandlers) getVersion(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("number")
	number, err := strconv.Atoi(raw)
	if err != nil || strconv.Itoa(number) != raw {
		// Not a number, too big, or not written the one canonical way ("01",
		// "+1"): one URL per version; anything else does not exist.
		writeDomainError(w, resume.ErrVersionNotFound)
		return
	}
	v, err := h.svc.GetResumeVersion(r.Context(), number)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeVersion(w, v)
}
