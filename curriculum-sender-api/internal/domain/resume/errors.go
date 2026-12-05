package resume

import "errors"

// ErrInvalid matches every broken business rule of a resume, so adapters can
// ask "is this the client's fault?" without listing each rule:
//
//	errors.Is(err, resume.ErrInvalid)
var ErrInvalid = errors.New("invalid resume")

// ruleError is a rule violation. Each rule is its own value (so errors.Is
// can tell ErrNameRequired from ErrCompanyRequired), and its Is method makes
// all of them also match ErrInvalid.
type ruleError struct{ msg string }

func (e *ruleError) Error() string        { return e.msg }
func (e *ruleError) Is(target error) bool { return target == ErrInvalid }

func ruleViolation(msg string) error { return &ruleError{msg: msg} }
