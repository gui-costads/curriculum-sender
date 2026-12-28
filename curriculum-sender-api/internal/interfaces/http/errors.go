package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// errorResponse is the body of every error: a summary plus, when there are
// several problems, one detail per problem.
type errorResponse struct {
	// Code is a stable identifier for the cases a client must tell apart
	// (the summary is for people and may be reworded). Empty when not needed.
	Code    string   `json:"code,omitempty"`
	Error   string   `json:"error"`
	Details []string `json:"details,omitempty"`
}

// writeDomainError is the only place where domain errors become HTTP status
// codes, so the domain never needs to know about HTTP.
func writeDomainError(w http.ResponseWriter, err error) {
	var wait *account.TooManyAttemptsError
	switch {
	// Signing in.
	case errors.Is(err, account.ErrCredentials):
		writeCodedError(w, http.StatusUnauthorized, "credentials_invalid", account.ErrCredentials.Error(), nil)
	case errors.Is(err, account.ErrCodeInvalid):
		writeCodedError(w, http.StatusUnauthorized, "code_invalid", account.ErrCodeInvalid.Error(), nil)
	case errors.Is(err, account.ErrChallengeInvalid):
		writeCodedError(w, http.StatusUnauthorized, "sign_in_expired", account.ErrChallengeInvalid.Error(), nil)
	case errors.Is(err, account.ErrSessionInvalid):
		writeCodedError(w, http.StatusUnauthorized, "signed_out", account.ErrSessionInvalid.Error(), nil)
	// Accepting an invitation. An e-mail that got an Account meanwhile is the
	// same to the visitor: this link no longer works.
	case errors.Is(err, account.ErrInvitationInvalid), errors.Is(err, account.ErrEmailTaken):
		writeCodedError(w, http.StatusNotFound, "invitation_invalid", account.ErrInvitationInvalid.Error(), nil)
	case errors.Is(err, account.ErrRecoveryInvalid):
		writeCodedError(w, http.StatusNotFound, "recovery_invalid", account.ErrRecoveryInvalid.Error(), nil)
	case errors.Is(err, account.ErrPasswordShort):
		writeCodedError(w, http.StatusUnprocessableEntity, "password_short", account.ErrPasswordShort.Error(), nil)
	case errors.Is(err, account.ErrPasswordLong):
		writeCodedError(w, http.StatusUnprocessableEntity, "password_long", account.ErrPasswordLong.Error(), nil)
	case errors.Is(err, account.ErrPasswordCommon):
		writeCodedError(w, http.StatusUnprocessableEntity, "password_common", account.ErrPasswordCommon.Error(), nil)
	case errors.As(err, &wait):
		// Rounded up: a client that waits this long is never refused again.
		seconds := int((wait.RetryAfter + time.Second - 1) / time.Second)
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeCodedError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, wait before trying again", nil)

	case errors.Is(err, account.ErrBusy):
		writeCodedError(w, http.StatusServiceUnavailable, "busy", account.ErrBusy.Error(), nil)

	// The Owner's own limits.
	case errors.Is(err, usage.ErrLimitReached):
		writeCodedError(w, http.StatusTooManyRequests, "spending_limit_reached", usage.ErrLimitReached.Error(), nil)
	case errors.Is(err, usage.ErrCallInProgress):
		writeCodedError(w, http.StatusConflict, "llm_call_in_progress", usage.ErrCallInProgress.Error(), nil)

	// Claude unavailable: first, so it wins over the kind of the request
	// (import, tailoring) it happened in.
	case errors.Is(err, upstream.ErrUnavailable):
		writeUpstreamError(w, err)

	case errors.Is(err, resumejson.ErrInvalidJSON):
		writeError(w, http.StatusBadRequest, "request body is not a valid resume document", details(err))
	case errors.Is(err, resume.ErrInvalid): // well-formed request, broken business rule
		writeError(w, http.StatusUnprocessableEntity, "resume is invalid", details(err))
	case errors.Is(err, resume.ErrVersionNotFound):
		writeError(w, http.StatusNotFound, "resume version not found", nil)
	case errors.Is(err, resume.ErrNotFound):
		writeCodedError(w, http.StatusNotFound, "resume_not_found", "no resume saved yet", nil)
	case errors.Is(err, resume.ErrVersionConflict):
		writeError(w, http.StatusConflict, "resume was changed at the same time, try again", nil)

	// Resume import.
	case errors.Is(err, resume.ErrUnsupportedFile): // before ErrInvalidImport, its parent
		writeError(w, http.StatusUnsupportedMediaType, "only PDF and DOCX files are accepted", []string{err.Error()})
	case errors.Is(err, resume.ErrInvalidImport):
		writeError(w, http.StatusUnprocessableEntity, "the files could not be imported", []string{err.Error()})
	case errors.Is(err, resume.ErrConversionFailed):
		writeError(w, http.StatusBadGateway, "Claude could not convert the files into a resume", []string{err.Error()})

	// Jobs and tailoring.
	case errors.Is(err, job.ErrUnreadable):
		// The request is fine, but the link could not be read: the Owner
		// sends it again with the job text pasted.
		writeCodedError(w, http.StatusUnprocessableEntity, "job_unreadable", `could not read the job from the link; send the job text in "description"`, []string{err.Error()})
	case errors.Is(err, job.ErrInvalid):
		writeCodedError(w, http.StatusUnprocessableEntity, "job_invalid", "job is invalid", details(err))
	case errors.Is(err, job.ErrNotFound):
		writeError(w, http.StatusNotFound, "job posting not found", nil)
	case errors.Is(err, tailoring.ErrNotFound):
		writeError(w, http.StatusNotFound, "tailored resume not found", nil)
	case errors.Is(err, tailoring.ErrFabrication):
		// Same code for the tailored resume and the cover letter: the front
		// already says which one it asked for.
		writeCodedError(w, http.StatusUnprocessableEntity, "fabrication", "the result had facts that are not in your resume, even after a new attempt; nothing was saved", details(err))
	case errors.Is(err, tailoring.ErrInvalidIgnoredTerms):
		writeError(w, http.StatusUnprocessableEntity, "ignored terms are invalid", details(err))
	case errors.Is(err, tailoring.ErrTailorFailed):
		// 502 Bad Gateway: the upstream service (Claude) gave an unusable answer.
		writeCodedError(w, http.StatusBadGateway, "tailor_failed", "Claude could not generate the tailored resume", []string{err.Error()})
	case errors.Is(err, tailoring.ErrInvalidGuidance):
		writeError(w, http.StatusUnprocessableEntity, "guidance is invalid", details(err))
	case errors.Is(err, tailoring.ErrQuestionsFailed):
		writeCodedError(w, http.StatusBadGateway, "questions_failed", "Claude could not prepare the questions", []string{err.Error()})
	case errors.Is(err, tailoring.ErrInvalidChat):
		writeError(w, http.StatusUnprocessableEntity, "chat is invalid", details(err))
	case errors.Is(err, tailoring.ErrChatFailed):
		writeCodedError(w, http.StatusBadGateway, "chat_failed", "Claude could not answer the question", []string{err.Error()})
	case errors.Is(err, tailoring.ErrLetterFailed):
		writeCodedError(w, http.StatusBadGateway, "letter_failed", "Claude could not write the cover letter", []string{err.Error()})
	default:
		// Unknown errors may contain internals (SQL, hosts...): log them, but
		// send the client only a generic message.
		slog.Error("unexpected error", "error", err)
		writeError(w, http.StatusInternalServerError, "internal error", nil)
	}
}

// upstreamCodes: what the Owner has to do differs for each kind, so each
// gets its own code.
var upstreamCodes = []struct {
	kind error
	code string
}{
	{upstream.ErrNoCredit, "llm_no_credit"},
	{upstream.ErrAuth, "llm_auth"},
	{upstream.ErrModelUnknown, "llm_model_unknown"},
	{upstream.ErrPriceUnknown, "llm_price_unknown"},
	{upstream.ErrRateLimited, "llm_rate_limited"},
	{upstream.ErrDown, "llm_unavailable"},
}

// writeUpstreamError answers 503 Service Unavailable: the request was fine,
// the service it depends on is not. The upstream message (request ids,
// account wording) goes to the log only.
func writeUpstreamError(w http.ResponseWriter, err error) {
	slog.Warn("LLM service unavailable", "error", err)
	code, msg := "llm_unavailable", upstream.ErrUnavailable.Error()
	for _, u := range upstreamCodes {
		if errors.Is(err, u.kind) {
			code, msg = u.code, u.kind.Error()
			break
		}
	}
	writeCodedError(w, http.StatusServiceUnavailable, code, msg, nil)
}

func writeError(w http.ResponseWriter, status int, msg string, details []string) {
	writeCodedError(w, status, "", msg, details)
}

func writeCodedError(w http.ResponseWriter, status int, code, msg string, details []string) {
	writeJSON(w, status, errorResponse{Code: code, Error: msg, Details: details})
}

// details splits an error built with errors.Join into one message per error.
func details(err error) []string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var out []string
		for _, e := range joined.Unwrap() {
			out = append(out, e.Error())
		}
		return out
	}
	return []string{err.Error()}
}
