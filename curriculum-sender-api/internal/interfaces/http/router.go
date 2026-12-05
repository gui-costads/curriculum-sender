// Package http is the driving adapter: it turns HTTP requests into calls to
// the application layer and maps results/errors back to HTTP responses.
package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter builds the API's routes. Since Go 1.22, http.ServeMux understands
// method + path patterns ("GET /health"), so no third-party router is needed;
// a request with another method gets 405 Method Not Allowed automatically.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handleHealth)
	return mux
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// writeJSON is the single place that serializes responses (DRY).
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("writing JSON response", "error", err)
	}
}
