package account

import (
	"errors"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// ChallengeLife is how long someone has between the password and the code.
const ChallengeLife = 10 * time.Minute

// ErrChallengeInvalid: the password has to be typed again.
var ErrChallengeInvalid = errors.New("the sign-in took too long or was replaced")

// Challenge is a sign-in whose password was right and whose second factor is
// still missing. It is not a Session and gives access to nothing: keeping
// them apart means no forgotten check can turn one into the other.
type Challenge struct {
	tokenHash TokenHash
	ownerID   owner.ID
	factor    SecondFactor
	setup     bool // the Account has no second factor yet: factor is the one offered
	createdAt time.Time
}

// NewChallenge returns the Challenge and its token, for the cookie only.
// enrolled says whether the Account already has a second factor.
func NewChallenge(id owner.ID, enrolled bool, now time.Time) (Challenge, string) {
	token := newToken()
	c := Challenge{tokenHash: HashToken(token), ownerID: id, setup: !enrolled, createdAt: now}
	if c.setup {
		c.factor = NewSecondFactor()
	}
	return c, token
}

// RestoreChallenge rebuilds a stored Challenge.
func RestoreChallenge(hash TokenHash, id owner.ID, f SecondFactor, setup bool, createdAt time.Time) Challenge {
	return Challenge{tokenHash: hash, ownerID: id, factor: f, setup: setup, createdAt: createdAt}
}

func (c Challenge) TokenHash() TokenHash { return c.tokenHash }
func (c Challenge) OwnerID() owner.ID    { return c.ownerID }
func (c Challenge) Factor() SecondFactor { return c.factor }
func (c Challenge) Setup() bool          { return c.setup }
func (c Challenge) CreatedAt() time.Time { return c.createdAt }

// SecondStep is what a right code changes, to be stored with the Session.
type SecondStep struct {
	Factor    SecondFactor
	NewCodes  []TokenHash // set on setup: Factor is new and these come with it
	SpentCode *TokenHash  // set when a recovery code was used instead of the app
}

// Check reports whether there is still time to answer.
func (c Challenge) Check(now time.Time) error {
	if now.Sub(c.createdAt) >= ChallengeLife {
		return ErrChallengeInvalid
	}
	return nil
}

// Answer checks what the person typed. On setup it also returns the recovery
// codes, which exist only in this return value. For a recovery code, whether
// it exists is known only when it is spent (SessionRepository.SignIn).
func (c Challenge) Answer(code string, now time.Time) (SecondStep, []string, error) {
	if err := c.Check(now); err != nil {
		return SecondStep{}, nil, err
	}
	if !c.setup {
		if hash, ok := parseRecoveryCode(code); ok {
			return SecondStep{Factor: c.factor, SpentCode: &hash}, nil, nil
		}
	}
	f, err := c.factor.Use(code, now)
	if err != nil || !c.setup {
		return SecondStep{Factor: f}, nil, err
	}
	codes, hashes := newRecoveryCodes()
	return SecondStep{Factor: f, NewCodes: hashes}, codes, nil
}
