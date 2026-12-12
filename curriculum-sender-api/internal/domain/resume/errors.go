package resume

import (
	"errors"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/domainerr"
)

// ErrInvalid matches every broken business rule of a resume, so adapters can
// ask "is this the client's fault?" without listing each rule:
//
//	errors.Is(err, resume.ErrInvalid)
var ErrInvalid = errors.New("invalid resume")

func ruleViolation(msg string) error { return domainerr.New(ErrInvalid, msg) }

func importViolation(msg string) error { return domainerr.New(ErrInvalidImport, msg) }
