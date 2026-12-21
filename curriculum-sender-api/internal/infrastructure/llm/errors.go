package llm

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
)

// classify gives a failed API call its upstream kind, so the Owner learns
// whether to buy credit, fix the key or wait — instead of "internal error".
// The original error stays in the chain for the log (it has the request id).
// Anything else (a bad request is our bug; a cancelled request is the Owner
// leaving) is returned as it was.
func classify(err error) error {
	if kind := kindOf(err); kind != nil {
		return fmt.Errorf("%w: %w", kind, err)
	}
	return err
}

func kindOf(err error) error {
	if noCredentials(err) {
		return upstream.ErrAuth
	}
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		var netErr *url.Error // no HTTP answer at all, after the SDK's retries
		if errors.As(err, &netErr) && !errors.Is(err, context.Canceled) {
			return upstream.ErrDown
		}
		return nil
	}

	switch {
	case noCredit(apiErr):
		return upstream.ErrNoCredit
	case apiErr.StatusCode == 401 || apiErr.StatusCode == 403:
		return upstream.ErrAuth
	// The routes we call are fixed (messages, models/{model}): a 404 there
	// can only be the model name, and the API says "model: <name>".
	case apiErr.StatusCode == 404 && apiErr.Type() == anthropic.ErrorTypeNotFoundError:
		return upstream.ErrModelUnknown
	case apiErr.StatusCode == 429:
		return upstream.ErrRateLimited
	case apiErr.StatusCode >= 500: // 500, 503, 529 overloaded
		return upstream.ErrDown
	}
	return nil
}

// noCredit recognizes an account without credit or over its spend limit.
// The API has typed signals for some cases (billing_error, a spend-limit
// error code), but the answer seen in practice is a plain 400
// invalid_request_error: only its message tells. Matching the message is
// fragile (its wording may change); if it does, the error falls back to the
// generic 500 and the log still shows the real message.
func noCredit(e *anthropic.Error) bool {
	if e.StatusCode == 402 || e.Type() == anthropic.ErrorTypeBillingError ||
		e.ErrorCode() == anthropic.ErrorCodeContractSpendLimitReached {
		return true
	}
	if e.StatusCode != 400 {
		return false
	}
	msg := strings.ToLower(e.Message)
	return strings.Contains(msg, "credit balance") || strings.Contains(msg, "usage limits")
}

// noCredentials recognizes the SDK's error for "no API key and no `ant auth
// login` profile", raised before any request is sent. The SDK has a
// sentinel for it (auth.ErrNoCredentials), but in an internal package that
// code outside the SDK cannot import, so only its fixed message tells. If
// the wording changes, this falls back to the generic 500, and the startup
// check in cmd/api still warns in the log.
func noCredentials(err error) bool {
	return strings.Contains(err.Error(), "no Anthropic credentials found")
}
