// Package job models the JobPosting (a job the Owner sent) and the
// JobDescription (the job's text), plus the ports to store and fetch them.
package job

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/ident"
)

// ErrInvalid matches every invalid input for a job (adapters map it to 422).
var ErrInvalid = errors.New("invalid job")

var (
	ErrInvalidURL       = domainerr.New(ErrInvalid, "job URL must be an absolute http(s) link")
	ErrEmptyDescription = domainerr.New(ErrInvalid, "job description is empty")
	ErrInvalidID        = domainerr.New(ErrInvalid, "job posting id is not a valid UUID")
)

// URL is the normalized link of a JobPosting. Two links to the same job
// (different case in the host, a #fragment, utm_* tracking parameters)
// normalize to the same URL, so the job is found again instead of duplicated.
//
// The struct wraps an unexported string: it can only be built by ParseURL,
// and it is comparable with ==.
type URL struct{ s string }

// ParseURL validates and normalizes a job link.
func ParseURL(raw string) (URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return URL{}, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return URL{}, fmt.Errorf("%w: %q", ErrInvalidURL, raw)
	}

	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment = "", "" // #apply, #top... point inside the same page

	q := u.Query()
	for key := range q {
		if strings.HasPrefix(strings.ToLower(key), "utm_") { // marketing tracking, not part of the job
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode() // Encode sorts the keys: a stable form for comparison

	return URL{s: u.String()}, nil
}

func (u URL) String() string { return u.s }

// Description is a JobDescription: the job's text, read from the link or
// pasted by the Owner. A Tailoring never happens without one.
type Description struct{ text string }

func NewDescription(text string) (Description, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Description{}, ErrEmptyDescription
	}
	return Description{text: text}, nil
}

func (d Description) String() string { return d.text }

// ID identifies a JobPosting (a random UUID: there can be many postings).
type ID string

// NewID returns a random UUID version 4.
func NewID() ID { return ID(ident.NewUUID()) }

// ParseID validates an id received from outside (a URL path, a database
// row). Upper-case hex is accepted and normalized to the canonical form.
func ParseID(s string) (ID, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !ident.IsUUID(s) {
		return "", ErrInvalidID
	}
	return ID(s), nil
}

// Posting is a JobPosting: the identity of a job the Owner sent. Its text is
// not stored here — each TailoredResume keeps the JobDescription it used.
type Posting struct {
	id        ID
	url       URL
	title     string
	company   string
	createdAt time.Time
}

// NewPosting creates a JobPosting with a new ID. Title and company come from
// the LLM and may be empty if the text did not say.
func NewPosting(u URL, title, company string, now time.Time) Posting {
	return Posting{
		id:        NewID(),
		url:       u,
		title:     strings.TrimSpace(title),
		company:   strings.TrimSpace(company),
		createdAt: now,
	}
}

// RestorePosting rebuilds a stored JobPosting (used by repositories).
func RestorePosting(id, rawURL, title, company string, createdAt time.Time) (Posting, error) {
	pid, err := ParseID(id)
	if err != nil {
		return Posting{}, err
	}
	u, err := ParseURL(rawURL)
	if err != nil {
		return Posting{}, err
	}
	return Posting{id: pid, url: u, title: title, company: company, createdAt: createdAt}, nil
}

func (p Posting) ID() ID               { return p.id }
func (p Posting) URL() URL             { return p.url }
func (p Posting) Title() string        { return p.title }
func (p Posting) Company() string      { return p.company }
func (p Posting) CreatedAt() time.Time { return p.createdAt }
