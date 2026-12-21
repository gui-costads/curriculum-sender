package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
)

// ResumeImporter is the use case behind POST /api/resume/import, declared by
// the consumer (see JobTailorer).
type ResumeImporter interface {
	ImportResume(ctx context.Context, files []application.UploadedFile) (application.ImportResult, error)
}

// maxImportBodyBytes caps the whole multipart body: 5 files of up to 10 MiB
// (the use case's limits) plus room for the multipart framing. The use case
// still checks each file; this only stops a huge upload early.
const maxImportBodyBytes = 51 << 20

// maxImportMemory is how much of the upload ParseMultipartForm keeps in
// memory; bigger files are spooled to temporary files on disk.
const maxImportMemory = 8 << 20

type importHandlers struct {
	importer ResumeImporter
}

// importResponse is the ResumeDraft plus what it still lacks to be saved.
// Nothing is saved: the Owner reviews the draft and sends it to PUT /api/resume.
type importResponse struct {
	Resume   json.RawMessage `json:"resume"`
	Problems []string        `json:"problems"` // [] when the draft is ready to save
	Usage    *usageResponse  `json:"usage,omitempty"`
}

// post reads the files of the multipart field "files" — what an
// <input type="file" name="files" multiple> sends.
func (h importHandlers) post(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBodyBytes)
	if err := r.ParseMultipartForm(maxImportMemory); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload is larger than %d MiB", maxImportBodyBytes>>20), nil)
			return
		}
		writeError(w, http.StatusBadRequest, `send the files as multipart/form-data in the field "files"`, []string{err.Error()})
		return
	}
	defer r.MultipartForm.RemoveAll() // deletes any temporary files: uploads are never stored

	files, err := readFiles(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "could not read the uploaded files", []string{err.Error()})
		return
	}

	result, err := h.importer.ImportResume(r.Context(), files)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	doc, err := resumejson.Marshal(result.Draft)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	problems := []string{}
	if result.Problems != nil {
		problems = details(result.Problems)
	}
	writeJSON(w, http.StatusOK, importResponse{Resume: doc, Problems: problems, Usage: newUsageResponse(result.Usage)})
}

func readFiles(r *http.Request) ([]application.UploadedFile, error) {
	headers := r.MultipartForm.File["files"]
	files := make([]application.UploadedFile, 0, len(headers))
	for _, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fh.Filename, err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", fh.Filename, err)
		}
		files = append(files, application.UploadedFile{Name: fh.Filename, Data: data})
	}
	return files, nil
}
