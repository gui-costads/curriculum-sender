// Package http is the driving adapter: it turns HTTP requests into calls to
// the application layer and maps results/errors back to HTTP responses.
package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/application"
)

// Services are the use cases behind the routes. A struct with named fields
// reads better at the call site than a long list of positional arguments.
type Services struct {
	Resumes     *application.ResumeService
	Importer    ResumeImporter
	Tailor      JobTailorer
	Jobs        JobReader
	LLM         LLMChecker
	Ignored     IgnoredTermsStore
	Usage       UsageReader
	Letters     CoverLetterWriter
	Chat        ChatAnswerer
	Questions   QuestionAsker
	Sessions    SessionManager
	Invitations InvitationAccepter
	Recoveries  Recoverer
	Profiles    ProfileManager
}

// NewRouter builds the API's routes. Since Go 1.22, http.ServeMux understands
// method + path patterns ("GET /health"), so no third-party router is needed;
// a request with another method gets 405 Method Not Allowed automatically.
func NewRouter(s Services, cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handleHealth)

	rh := resumeHandlers{svc: s.Resumes}
	mux.HandleFunc("PUT /api/resume", rh.put)
	mux.HandleFunc("GET /api/resume", rh.get)
	mux.HandleFunc("POST /api/resume/additions", rh.postAdditions)
	mux.HandleFunc("GET /api/resume/versions/{number}", rh.getVersion)
	mux.HandleFunc("POST /api/resume/import", importHandlers{importer: s.Importer}.post)

	jh := jobHandlers{tailor: s.Tailor, reader: s.Jobs}
	mux.HandleFunc("POST /api/jobs", jh.post)
	mux.HandleFunc("GET /api/jobs", jh.list)
	mux.HandleFunc("POST /api/jobs/questions", questionHandlers{asker: s.Questions}.post)
	mux.HandleFunc("GET /api/jobs/{id}", jh.get)
	mux.HandleFunc("POST /api/jobs/{id}/tailored-resumes/{tailoredId}/cover-letters", letterHandlers{writer: s.Letters}.post)
	mux.HandleFunc("POST /api/jobs/{id}/tailored-resumes/{tailoredId}/chat", chatHandlers{chat: s.Chat}.post)
	ih := ignoredTermsHandlers{store: s.Ignored}
	mux.HandleFunc("GET /api/coverage/ignored-terms", ih.get)
	mux.HandleFunc("PUT /api/coverage/ignored-terms", ih.put)
	mux.HandleFunc("GET /api/llm/status", llmHandlers{checker: s.LLM}.status)
	mux.HandleFunc("GET /api/usage/monthly", usageHandlers{reader: s.Usage}.monthly)
	sh := sessionHandlers{sessions: s.Sessions}
	mux.HandleFunc("POST "+sessionPath, sh.post)
	mux.HandleFunc("POST "+sessionCodePath, sh.postCode)
	mux.HandleFunc("GET "+sessionPath, sh.get)
	mux.HandleFunc("DELETE "+sessionPath, sh.delete)
	nh := invitationHandlers{invitations: s.Invitations}
	mux.HandleFunc("POST "+invitationPath, nh.post)
	mux.HandleFunc("POST "+invitationAcceptPath, nh.accept)
	vh := recoveryHandlers{recoveries: s.Recoveries}
	mux.HandleFunc("POST "+recoveryPath, vh.post)
	mux.HandleFunc("POST "+recoveryAcceptPath, vh.accept)
	ah := accountHandlers{profiles: s.Profiles}
	mux.HandleFunc("GET "+accountPath, ah.get)
	mux.HandleFunc("POST "+accountPath+"/password", ah.postPassword)
	mux.HandleFunc("POST "+accountPath+"/second-factor", ah.postSecondFactor)
	mux.HandleFunc("POST "+accountPath+"/second-factor/activation", ah.postActivation)
	mux.HandleFunc("POST "+accountPath+"/recovery-codes", ah.postRecoveryCodes)
	mux.HandleFunc("DELETE "+accountPath+"/sessions", ah.deleteSessions)
	mux.HandleFunc("POST "+accountPath+"/deletion", ah.postDeletion)
	if cfg.Front != nil {
		// The least specific pattern: it gets only what no route above matches.
		mux.Handle("GET /", cfg.Front)
	}
	return secure(identify(mux, s.Sessions), cfg)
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
