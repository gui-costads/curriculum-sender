package resume

import (
	"errors"
	"fmt"
	"time"
)

// ErrInvalidVersionNumber is returned when a version number is below 1.
var ErrInvalidVersionNumber = errors.New("version number must be at least 1")

// Version is an immutable snapshot of the Owner's Resume (a ResumeVersion in
// the glossary). Every save creates a new Version; the highest number is the
// active one. Because an installation has a single Owner with a single Resume,
// the sequential number is enough to identify a Version — no UUID needed.
//
// All fields are unexported and there are no setters: once built, a Version
// can never change.
type Version struct {
	number    int
	content   Resume
	createdAt time.Time
}

// FirstVersion creates version 1 of the Owner's Resume.
func FirstVersion(content Resume, now time.Time) (Version, error) {
	return newVersion(1, content, now)
}

// Next creates the version that follows v with new content. v itself is untouched.
func (v Version) Next(content Resume, now time.Time) (Version, error) {
	return newVersion(v.number+1, content, now)
}

// RestoreVersion rebuilds a Version that was already persisted (used by
// repositories). It applies the same rules as creating a new one.
func RestoreVersion(number int, content Resume, createdAt time.Time) (Version, error) {
	return newVersion(number, content, createdAt)
}

func newVersion(number int, content Resume, createdAt time.Time) (Version, error) {
	if number < 1 {
		return Version{}, fmt.Errorf("%w: got %d", ErrInvalidVersionNumber, number)
	}
	if err := content.Validate(); err != nil {
		return Version{}, err
	}
	return Version{number: number, content: content.clone(), createdAt: createdAt}, nil
}

func (v Version) Number() int          { return v.number }
func (v Version) CreatedAt() time.Time { return v.createdAt }

// Content returns a copy of the resume, so callers cannot modify the Version
// through it.
func (v Version) Content() Resume { return v.content.clone() }
