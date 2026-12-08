// Package domainerr builds "kinds" of domain errors.
//
// A domain often has many specific errors (name is required, company is
// required, ...) that adapters only need to classify ("is this an invalid
// resume?"). New returns a specific error that also matches a parent:
//
//	var ErrInvalid = errors.New("invalid resume")
//	var ErrNameRequired = domainerr.New(ErrInvalid, "name is required")
//
//	errors.Is(ErrNameRequired, ErrNameRequired) // true: its own identity
//	errors.Is(ErrNameRequired, ErrInvalid)      // true: its kind
//
// Extracted after the third copy of this pattern (resume, tailoring, job):
// the "rule of three" from DRY.
package domainerr

// New returns an error with message msg that also matches parent.
func New(parent error, msg string) error {
	return &kindError{msg: msg, parent: parent}
}

type kindError struct {
	msg    string
	parent error
}

func (e *kindError) Error() string { return e.msg }

// Is is called by errors.Is: returning true for the parent is what makes
// the specific error also count as its kind.
func (e *kindError) Is(target error) bool { return target == e.parent }
