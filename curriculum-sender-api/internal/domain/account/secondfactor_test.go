package account

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

// The examples of RFC 6238 (SHA-1), so any authenticator app agrees with us.
var rfcSecret = []byte("12345678901234567890")

func TestSecondFactor_RFCExamples(t *testing.T) {
	for at, code := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if _, err := RestoreSecondFactor(rfcSecret, 0).Use(code, time.Unix(at, 0)); err != nil {
			t.Errorf("at %d, %s was refused: %v", at, code, err)
		}
	}
}

func TestSecondFactor_Use(t *testing.T) {
	at := time.Unix(1111111109, 0) // the last second of its 30
	const code = "081804"
	tests := []struct {
		name, code string
		after      time.Duration
		ok         bool
	}{
		{"now", code, 0, true},
		{"typed with a space", " 081 804 ", 0, true},
		{"one step late", code, 30 * time.Second, true},
		{"clock one step behind", code, -30 * time.Second, true},
		{"two steps late", code, 31 * time.Second, false},
		{"two steps early", code, -60 * time.Second, false},
		{"wrong", "081805", 0, false},
		{"short", "81804", 0, false},
		{"empty", "", 0, false},
		{"not digits", "08180a", 0, false},
	}
	for _, tt := range tests {
		_, err := RestoreSecondFactor(rfcSecret, 0).Use(tt.code, at.Add(tt.after))
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrCodeInvalid)) {
			t.Errorf("%s: %v, want ok = %v", tt.name, err, tt.ok)
		}
	}
}

// Someone who saw the code being typed cannot use it again.
func TestSecondFactor_CodeWorksOnce(t *testing.T) {
	at := time.Unix(1111111109, 0)
	used, err := RestoreSecondFactor(rfcSecret, 0).Use("081804", at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := used.Use("081804", at); !errors.Is(err, ErrCodeInvalid) {
		t.Errorf("the same code again: %v", err)
	}
}

func TestSecondFactor_URI(t *testing.T) {
	e, _ := ParseEmail("ada+cv@example.com")
	f := NewSecondFactor()
	u, err := url.Parse(f.URI(e))
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/Curriculum Sender:ada+cv@example.com" {
		t.Fatalf("URI = %s, %v", f.URI(e), err)
	}
	if u.Query().Get("secret") != f.Key() || u.Query().Get("issuer") != "Curriculum Sender" || strings.Contains(f.URI(e), "Curriculum+Sender") {
		t.Errorf("URI = %s", f.URI(e))
	}
	if len(f.Key()) != 32 || f.Key() == NewSecondFactor().Key() {
		t.Errorf("Key = %q", f.Key())
	}
}

func TestChallenge_Setup(t *testing.T) {
	c, token := NewChallenge(owner.NewID(), false, now)
	if !c.Setup() || c.TokenHash() != HashToken(token) || len(c.Factor().Secret()) != 20 {
		t.Fatalf("challenge = %+v", c)
	}
	step, codes, err := c.Answer(c.Factor().codeAt(now.Unix()/30), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 || len(step.NewCodes) != 10 || step.SpentCode != nil || step.Factor.LastStep() != now.Unix()/30 {
		t.Fatalf("step = %+v, %d codes", step, len(codes))
	}
	seen := map[string]bool{}
	for i, code := range codes {
		if h, ok := parseRecoveryCode(strings.ToLower(code)); !ok || h != step.NewCodes[i] || len(code) != 19 || seen[code] {
			t.Errorf("code %q", code)
		}
		seen[code] = true
	}
	// A recovery code proves nothing before there is a second factor.
	if _, _, err := c.Answer(codes[0], now); !errors.Is(err, ErrCodeInvalid) {
		t.Errorf("a recovery code during setup: %v", err)
	}
}

func TestChallenge_Answer(t *testing.T) {
	c, _ := NewChallenge(owner.NewID(), true, now)
	if c.Setup() || c.Factor().Secret() != nil {
		t.Fatalf("challenge = %+v", c)
	}
	c = RestoreChallenge(c.TokenHash(), c.OwnerID(), RestoreSecondFactor(rfcSecret, 0), false, now)
	step, codes, err := c.Answer(c.Factor().codeAt(now.Unix()/30), now)
	if err != nil || codes != nil || step.NewCodes != nil || step.SpentCode != nil || step.Factor.LastStep() == 0 {
		t.Errorf("app code: %+v, %v, %v", step, codes, err)
	}
	step, _, err = c.Answer(" abcd efgh-ijkl-mnop ", now)
	if err != nil || step.SpentCode == nil || *step.SpentCode != HashToken("ABCDEFGHIJKLMNOP") {
		t.Errorf("recovery code: %+v, %v", step, err)
	}
	if _, _, err := c.Answer("000000x", now); !errors.Is(err, ErrCodeInvalid) {
		t.Errorf("wrong: %v", err)
	}
	if _, _, err := c.Answer(c.Factor().codeAt(now.Unix()/30+20), now.Add(10*time.Minute)); !errors.Is(err, ErrChallengeInvalid) {
		t.Errorf("after 10 minutes: %v", err)
	}
}

func TestCheckCodeAttempt(t *testing.T) {
	if err := CheckCodeAttempt(Failures{4, now}, now); err != nil {
		t.Error(err)
	}
	var wait *TooManyAttemptsError
	if err := CheckCodeAttempt(Failures{5, now}, now); !errors.As(err, &wait) || wait.RetryAfter != 30*time.Second {
		t.Errorf("5 mistakes: %v", err)
	}
}

func TestRecoveryLink(t *testing.T) {
	e, _ := ParseEmail("ada@example.com")
	a, _ := Restore(string(owner.NewID()), e.String(), "hash", now, time.Time{})
	r, token, err := NewRecoveryLink(a, true, now)
	if err != nil || r.TokenHash() != HashToken(token) || r.OwnerID() != a.OwnerID() || r.Email() != e || !r.ResetsSecondFactor() {
		t.Fatalf("link = %+v, %v", r, err)
	}
	if err := r.Check(now.Add(time.Hour - time.Second)); err != nil {
		t.Error(err)
	}
	if err := r.Check(now.Add(time.Hour)); !errors.Is(err, ErrRecoveryInvalid) {
		t.Errorf("after an hour: %v", err)
	}
	if _, _, err := NewRecoveryLink(a.Disable(now), false, now); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled: %v", err)
	}
}

// A secret lost on the way (an empty column, a wrong Scan) must close the
// door: anyone can compute the codes of an empty secret.
func TestSecondFactor_EmptySecret(t *testing.T) {
	now := time.Now()
	f := RestoreSecondFactor(nil, 0)
	if _, err := f.Use(f.codeAt(now.Unix()/stepSeconds), now); !errors.Is(err, ErrCodeInvalid) {
		t.Errorf("an empty secret accepted its code: %v", err)
	}
}
