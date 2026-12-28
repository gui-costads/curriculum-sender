package application

import (
	"sync"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

// turns lets one request at a time do something expensive for the same key.
// Every password check waits in one short queue (password.Argon2id), and
// whoever is right is never made to wait: one person repeating a request
// would otherwise fill it and keep everybody from signing in. The zero value
// is ready to use.
type turns struct {
	taken sync.Map // a map several requests can use at once
}

// take returns account.ErrBusy when key is in use. Call done at the end.
func (t *turns) take(key any) (done func(), err error) {
	if _, busy := t.taken.LoadOrStore(key, true); busy {
		return nil, account.ErrBusy
	}
	return func() { t.taken.Delete(key) }, nil
}
