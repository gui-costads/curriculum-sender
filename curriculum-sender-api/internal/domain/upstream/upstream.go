// Package upstream names the ways the external service behind a port (the
// LLM that tailors and converts resumes) can be unavailable.
//
// These are not answers about the resume: the request never got a usable
// answer, and only the Owner can fix it (buy credit, fix the key) or wait.
// Ports return them so the HTTP layer can tell the Owner which one it was
// without knowing which SDK or provider is behind the port.
package upstream

import (
	"errors"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
)

// ErrUnavailable is the parent of every error in this package.
var ErrUnavailable = errors.New("the LLM service is unavailable")

// The kinds of ErrUnavailable, each matching it too.
var (
	// ErrNoCredit: the account has no credit left or hit a spend limit.
	ErrNoCredit = domainerr.New(ErrUnavailable, "the LLM account has no credit left or reached its spend limit")
	// ErrAuth: the API key is missing, invalid, revoked or not allowed.
	ErrAuth = domainerr.New(ErrUnavailable, "the LLM service credential is missing or was rejected")
	// ErrModelUnknown: the configured model name does not exist (a typo in
	// ANTHROPIC_MODEL, or a model that was retired).
	ErrModelUnknown = domainerr.New(ErrUnavailable, "the configured LLM model does not exist")
	// ErrPriceUnknown: the configured model has no price in our table, so
	// what it spends could not be held to a limit.
	ErrPriceUnknown = domainerr.New(ErrUnavailable, "the configured LLM model has no known price")
	// ErrRateLimited: too many requests for now, even after the SDK's retries.
	ErrRateLimited = domainerr.New(ErrUnavailable, "the LLM service is rate limiting the requests")
	// ErrDown: overloaded, failing or unreachable, even after the SDK's retries.
	ErrDown = domainerr.New(ErrUnavailable, "the LLM service is overloaded or unreachable")
)
