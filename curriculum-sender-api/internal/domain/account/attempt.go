package account

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// Limits on guessing passwords. Mistakes make the next try wait longer; they
// never lock the Account, which would let anyone lock out anyone.
const (
	personFree  = 5  // mistakes with one e-mail, from one address, before waiting
	addressFree = 20 // mistakes from one address, whatever the e-mail
	networkFree = 60 // mistakes from one network (Attempt.Network); more, because it can have several homes
	codeFree    = 5  // wrong second-factor codes of one Account, from anywhere
	firstWait   = 30 * time.Second
	maxWait     = 15 * time.Minute

	// PersonWindow (also for codes) and AddressWindow (also for networks) are
	// how long a mistake counts.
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
	// Network is the IPv6 /48 the address is in, or the address itself: a
	// connection may have 65,536 different /64 to change to.
	Network string
	At      time.Time
}

func NewAttempt(e Email, id owner.ID, address string, at time.Time) Attempt {
	return Attempt{Subject: sha256.Sum256([]byte(e.String())), OwnerID: id, Address: address, Network: network(address), At: at}
}

func network(address string) string {
	p, err := netip.ParsePrefix(address)
	if err != nil || p.Bits() < 48 {
		return address
	}
	return netip.PrefixFrom(p.Addr(), 48).Masked().String()
}

// Failures are the recent mistakes counted together.
type Failures struct {
	Count int
	Last  time.Time
}

// AttemptRule decides whether an Attempt may go on, given the mistakes
// before it (CheckAttempt).
type AttemptRule func(person, address, network Failures) error

// TooManyAttemptsError: try again after RetryAfter.
type TooManyAttemptsError struct{ RetryAfter time.Duration }

func (e *TooManyAttemptsError) Error() string {
	return fmt.Sprintf("too many attempts: try again in %v", e.RetryAfter)
}

// CheckAttempt returns a *TooManyAttemptsError while the person, the address
// or the network has to wait.
func CheckAttempt(person, address, network Failures, now time.Time) error {
	return tooMany(max(remaining(person, personFree, now), remaining(address, addressFree, now), remaining(network, networkFree, now)))
}

// CheckCodeAttempt is the same for second-factor codes. Mistakes from every
// address count together: a code has only 6 digits, and only someone who
// already knows the password can make them, so no stranger can make the
// person wait.
func CheckCodeAttempt(codes Failures, now time.Time) error {
	return tooMany(remaining(codes, codeFree, now))
}

func tooMany(wait time.Duration) error {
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
