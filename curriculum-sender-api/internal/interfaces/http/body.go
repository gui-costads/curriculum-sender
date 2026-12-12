package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// maxBodyBytes caps every request body: a resume or a job text is a few KB,
// so 1 MiB is generous and protects the server from huge uploads.
const maxBodyBytes = 1 << 20

// readBody reads a JSON request body up to maxBodyBytes. On failure it has
// already written the error response, and ok is false.
func readBody(w http.ResponseWriter, r *http.Request) (body []byte, ok bool) {
	if !isJSON(r) {
		// text/plain and form bodies can be sent cross-site without a CORS
		// preflight; demanding application/json is a second lock against CSRF.
		writeError(w, http.StatusUnsupportedMediaType, `send the body as JSON with "Content-Type: application/json"`, nil)
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is larger than 1 MiB", nil)
			return nil, false
		}
		writeError(w, http.StatusBadRequest, "could not read request body", nil)
		return nil, false
	}
	return body, true
}

// decodeStrict decodes exactly one JSON value, rejecting unknown fields (a
// typo like "decription" must fail, not be silently ignored).
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("unexpected data after the JSON value")
	}
	return nil
}
