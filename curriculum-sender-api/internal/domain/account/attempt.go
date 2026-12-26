package account

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// Limits on guessing passwords. Mistakes make the next try wait longer; they
// never lock the Account, which would let anyone lock out anyone.
const (
	personFree  = 5  // mistakes with one e-mail, from one address, before waiting
	addressFree = 20 // mistakes from one address, whatever the e-mail
	firstWait   = 30 * time.Second
	maxWait     = 15 * time.Minute

	// PersonWindow and AddressWindow are how long a mistake counts.
	PersonWindow  = 24 * time.Hour
	AddressWindow = time.Hour
	// EventLife is how long the security log is kept.
	EventLife = 90 * 24 * time.Hour
)

// Attempt is someone trying to sign in.
type Attempt struct {
	// Subject stands for the e-mail typed. It is a hash because people
	// sometimes type the password in that field, and this goes to a log.
	Subject TokenHash
	OwnerID owner.ID // empty when the e-mail has no Account
	Address string
	At      time.Time
}

func NewAttempt(e Email, id owner.ID, address string, at time.Time) Attempt {
	return Attempt{Subject: sha256.Sum256([]byte(e.String())), OwnerID: id, Address: address, At: at}
}

// Failures are the recent mistakes counted together.
type Failures struct {
	Count int
	Last  time.Time
}

// AttemptRule decides whether an Attempt may go on, given the mistakes
// before it (CheckAttempt).
type AttemptRule func(person, address Failures) error

// TooManyAttemptsError: try again after RetryAfter.
type TooManyAttemptsError struct{ RetryAfter time.Duration }

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("too many attempts: try again in %v", e.RetryAfter)
}

// CheckAttempt returns a *TooManyAttemptsError while the person or the
// address has to wait.
func CheckAttempt(person, address Failures, now time.Time) error {
	wait := max(remaining(person, personFree, now), remaining(address, addressFree, now))
	if wait > 0 {
		return &TooManyAttemptsError{RetryAfter: wait}
	}
	return nil
}

// remaining is what is left of the wait: 30 s, doubling with each mistake
// past the free ones, up to 15 min.
func remaining(f Failures, free int, now time.Time) time.Duration {
	if f.Count < free {
		return 0
	}
	wait := firstWait
	for i := free; i < f.Count && wait < maxWait; i++ {
		wait *= 2
	}
	return min(wait, maxWait) - now.Sub(f.Last)
}
