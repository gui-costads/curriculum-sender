package account

import (
	"errors"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

const (
	sessionIdle = 7 * 24 * time.Hour
	// SessionLife is the longest a Session lasts, however much it is used.
	SessionLife = 30 * 24 * time.Hour
	// touchEvery is how precise LastUsedAt is; see NeedsTouch.
	touchEvery = time.Hour
)

var (
	// ErrSessionInvalid: signed out, expired or never existed.
	ErrSessionInvalid = errors.New("not signed in")
	// ErrCredentials is the only answer to a refused sign-in. Which part was
	// wrong, or that the Account is disabled, would tell a stranger who has
	// an account here.
	ErrCredentials = errors.New("the e-mail or the password is wrong")
)

// Session keeps one browser signed in. Like an Invitation, we store only its
// token's hash; the token lives in that browser's cookie.
type Session struct {
	tokenHash  TokenHash
	ownerID    owner.ID
	createdAt  time.Time
	lastUsedAt time.Time
}

// NewSession returns the Session and its token. The token is always new,
// never one the browser sent (session fixation).
func NewSession(id owner.ID, now time.Time) (Session, string) {
	token := newToken()
	return RestoreSession(HashToken(token), id, now, now), token
}

// RestoreSession rebuilds a stored Session.
func RestoreSession(hash TokenHash, id owner.ID, createdAt, lastUsedAt time.Time) Session {
	return Session{tokenHash: hash, ownerID: id, createdAt: createdAt, lastUsedAt: lastUsedAt}
}

func (s Session) TokenHash() TokenHash  { return s.tokenHash }
func (s Session) OwnerID() owner.ID     { return s.ownerID }
func (s Session) CreatedAt() time.Time  { return s.createdAt }
func (s Session) LastUsedAt() time.Time { return s.lastUsedAt }

// Check reports whether the Session still works: 7 days without use or 30
// days in total end it.
func (s Session) Check(now time.Time) error {
	if now.Sub(s.lastUsedAt) >= sessionIdle || now.Sub(s.createdAt) >= SessionLife {
		return ErrSessionInvalid
	}
	return nil
}

// NeedsTouch reports whether this use is worth recording: once an hour is
// enough to count days, and avoids a write on every request.
func (s Session) NeedsTouch(now time.Time) bool { return now.Sub(s.lastUsedAt) >= touchEvery }
