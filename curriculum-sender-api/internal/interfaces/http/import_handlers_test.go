package http

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

type fakeImporter struct {
	result application.ImportResult
	err    error
	files  []application.UploadedFile
	called bool
}

func (f *fakeImporter) ImportResume(_ context.Context, files []application.UploadedFile) (application.ImportResult, error) {
	f.called = true
	f.files = files
	return f.result, f.err
}

func newImportRouter(importer *fakeImporter) http.Handler {
	s := testServices()
	s.Importer = importer
	return NewRouter(s, testConfig)
}

// postFiles sends a multipart/form-data request, as a browser form does.
func postFiles(t *testing.T, h http.Handler, files map[string][]byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, data := range files {
		part, err := mw.CreateFormFile("files", name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(data)
	}
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/resume/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType()) // includes the boundary
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type importBody struct {
	Resume struct {
		Name string `json:"name"`
	} `json:"resume"`
	Problems []string `json:"problems"`
}

func TestImportResume_ReturnsTheDraft(t *testing.T) {
	importer := &fakeImporter{result: application.ImportResult{Draft: resume.Resume{Name: "Ada"}}}

	rec := postFiles(t, newImportRouter(importer), map[string][]byte{"cv.pdf": []byte("%PDF-1.7")})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	if len(importer.files) != 1 || importer.files[0].Name != "cv.pdf" || string(importer.files[0].Data) != "%PDF-1.7" {
		t.Errorf("use case got %+v", importer.files)
	}
	got := decode[importBody](t, rec)
	if got.Resume.Name != "Ada" || got.Problems == nil || len(got.Problems) != 0 {
		t.Errorf("body = %+v, want the draft and an empty problems list", got)
	}
}

// The Owner sees what the import cost right away, in the same shape as a
// tailored resume's usage; no usage (unknown) means no field.
func TestImportResume_ReturnsTheUsage(t *testing.T) {
	importer := &fakeImporter{result: application.ImportResult{
		Draft: resume.Resume{Name: "Ada"},
		Usage: usage.Usage{Model: "claude-haiku-5-5", InputTokens: 4000, OutputTokens: 1500, CostMicroUSD: 1150, CostKnown: true},
	}}
	rec := postFiles(t, newImportRouter(importer), map[string][]byte{"cv.pdf": []byte("%PDF-1.7")})
	if !strings.Contains(rec.Body.String(), `"usage":{"model":"claude-haiku-5-5","inputTokens":4000,"outputTokens":1500,"costMicroUsd":1150}`) {
		t.Errorf("body = %s, want the usage", rec.Body)
	}

	importer.result.Usage = usage.Usage{}
	rec = postFiles(t, newImportRouter(importer), map[string][]byte{"cv.pdf": []byte("%PDF-1.7")})
	if strings.Contains(rec.Body.String(), `"usage"`) {
		t.Errorf("body = %s, want no usage field", rec.Body)
	}
}

func TestImportResume_ListsTheDraftProblems(t *testing.T) {
	importer := &fakeImporter{result: application.ImportResult{
		Draft:    resume.Resume{},
		Problems: errors.Join(resume.ErrNameRequired, resume.ErrNoExperienceOrEducation),
	}}

	rec := postFiles(t, newImportRouter(importer), map[string][]byte{"a.pdf": []byte("%PDF"), "b.docx": []byte("PK")})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	if len(importer.files) != 2 {
		t.Errorf("use case got %d files, want 2", len(importer.files))
	}
	if got := decode[importBody](t, rec); len(got.Problems) != 2 {
		t.Errorf("problems = %v, want 2", got.Problems)
	}
}

func TestImportResume_NotMultipart(t *testing.T) {
	importer := &fakeImporter{}
	rec := do(t, newImportRouter(importer), http.MethodPost, "/api/resume/import", `{"files": []}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body %s", rec.Code, rec.Body)
	}
	if importer.called {
		t.Error("use case called without files")
	}
}

func TestImportResume_ErrorStatuses(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"unsupported file", fmt.Errorf("cv.txt: %w", resume.ErrUnsupportedFile), http.StatusUnsupportedMediaType},
		{"too many files", resume.ErrTooManyFiles, http.StatusUnprocessableEntity},
		{"unreadable docx", fmt.Errorf("cv.docx: %w", resume.ErrUnreadableFile), http.StatusUnprocessableEntity},
		{"conversion failed", fmt.Errorf("%w: refused", resume.ErrConversionFailed), http.StatusBadGateway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postFiles(t, newImportRouter(&fakeImporter{err: tt.err}), map[string][]byte{"cv": []byte("x")})
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if got := decode[errorBody](t, rec); len(got.Details) == 0 || !strings.Contains(got.Details[0], tt.err.Error()) {
				t.Errorf("details = %v, want the error with the file name", got.Details)
			}
		})
	}
}

func TestImportResume_BodyTooLarge(t *testing.T) {
	importer := &fakeImporter{}
	huge := bytes.Repeat([]byte("a"), maxImportBodyBytes+1)
	rec := postFiles(t, newImportRouter(importer), map[string][]byte{"big.pdf": huge})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", rec.Code)
	}
	if importer.called {
		t.Error("use case called with a body over the limit")
	}
}
