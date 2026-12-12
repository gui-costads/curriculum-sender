package fetcher

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
)

// Limits for reading a job page (decided in grilling Q25).
const (
	defaultTimeout  = 15 * time.Second
	defaultMaxBytes = 2 << 20 // 2 MiB
	defaultMinChars = 300     // less than this is a login wall or a JavaScript-only page
	userAgent       = "Mozilla/5.0 (compatible; curriculum-sender/1.0)"
)

// HTTPFetcher implements job.Fetcher by downloading the job's page.
type HTTPFetcher struct {
	client   *http.Client
	maxBytes int64
	minChars int
}

// New returns a fetcher with the default limits.
func New() *HTTPFetcher {
	return &HTTPFetcher{
		// Client.Timeout covers the whole request: connect, redirects and body;
		// the guard lets it reach only public web addresses (guard.go).
		client:   guardedClient(defaultTimeout),
		maxBytes: defaultMaxBytes,
		minChars: defaultMinChars,
	}
}

// Fetch downloads the page and extracts its text. Every failure is reported
// as job.ErrUnreadable with the reason, so the Owner knows to paste the text.
func (f *HTTPFetcher) Fetch(ctx context.Context, u job.URL) (job.Description, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return job.Description{}, unreadable("%v", err)
	}
	// Some sites reject Go's default User-Agent; this one says who we are.
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html")

	resp, err := f.client.Do(req) // follows up to 10 redirects by default
	if err != nil {
		return job.Description{}, unreadable("%v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return job.Description{}, unreadable("the site answered %s", resp.Status)
	}
	if mt, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mt != "text/html" {
		return job.Description{}, unreadable("the link is %q, not an HTML page", mt)
	}

	// Read at most maxBytes+1: one extra byte tells "exactly the limit" from "too large".
	body, err := io.ReadAll(io.LimitReader(resp.Body, f.maxBytes+1))
	if err != nil {
		return job.Description{}, unreadable("%v", err)
	}
	if int64(len(body)) > f.maxBytes {
		return job.Description{}, unreadable("the page is larger than %d bytes", f.maxBytes)
	}

	text, err := extractText(bytes.NewReader(body))
	if err != nil {
		return job.Description{}, unreadable("%v", err)
	}
	if n := utf8.RuneCountInString(text); n < f.minChars {
		return job.Description{}, unreadable(
			"the page has only %d characters of text (it may need JavaScript or a login)", n)
	}
	return job.NewDescription(text)
}

func unreadable(format string, args ...any) error {
	return fmt.Errorf("%w: %s", job.ErrUnreadable, fmt.Sprintf(format, args...))
}

// Compile-time check that the type satisfies the port.
var _ job.Fetcher = (*HTTPFetcher)(nil)
