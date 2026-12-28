package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

type fakeSessions struct {
	refuse, refuseCode error
	before, beforeCode account.Failures // what the rules see
	attempts           []account.Attempt
	codeAttempts       int
	challenges         map[account.TokenHash]account.Challenge
	factor             *account.SecondFactor
	recovery           map[account.TokenHash]bool
	sessions           map[account.TokenHash]account.Session
	touched            int
	email              account.Email
}

func (f *fakeSessions) BeginAttempt(_ context.Context, a account.Attempt, rule account.AttemptRule) (int64, error) {
	if f.refuse != nil {
		return 0, f.refuse
	}
	if err := rule(f.before, f.before, f.before); err != nil {
		return 0, err
	}
	f.attempts = append(f.attempts, a)
	return int64(len(f.attempts)), nil
}

func (f *fakeSessions) HasSecondFactor(context.Context, owner.ID) (bool, error) {
	return f.factor != nil, nil
}

func (f *fakeSessions) AcceptPassword(_ context.Context, _ int64, _ account.Account, c account.Challenge) error {
	f.challenges[c.TokenHash()] = c
	return nil
}

func (f *fakeSessions) FindChallenge(_ context.Context, h account.TokenHash) (account.Challenge, account.Email, error) {
	c, ok := f.challenges[h]
	if !ok {
		return account.Challenge{}, account.Email{}, account.ErrChallengeInvalid
	}
	if !c.Setup() {
		c = account.RestoreChallenge(h, c.OwnerID(), *f.factor, false, c.CreatedAt())
	}
	return c, f.email, nil
}

func (f *fakeSessions) BeginCode(_ context.Context, _ owner.ID, _ string, _ time.Time, rule func(account.Failures) error) (int64, error) {
	if f.refuseCode != nil {
		return 0, f.refuseCode
	}
	if err := rule(f.beforeCode); err != nil {
		return 0, err
	}
	f.codeAttempts++
	return 100, nil
}

func (f *fakeSessions) SignIn(_ context.Context, _ int64, c account.TokenHash, step account.SecondStep, s account.Session, previous account.TokenHash) error {
	if step.SpentCode != nil {
		if !f.recovery[*step.SpentCode] {
			return account.ErrCodeInvalid
		}
		delete(f.recovery, *step.SpentCode)
	}
	for _, h := range step.NewCodes {
		f.recovery[h] = true
	}
	f.factor = &step.Factor
	delete(f.challenges, c)
	delete(f.sessions, previous)
	f.sessions[s.TokenHash()] = s
	return nil
}

func (f *fakeSessions) FindSession(_ context.Context, h account.TokenHash) (account.Session, account.Email, error) {
	s, ok := f.sessions[h]
	if !ok {
		return account.Session{}, account.Email{}, account.ErrSessionInvalid
	}
	return s, f.email, nil
}

func (f *fakeSessions) TouchSession(_ context.Context, h account.TokenHash, at time.Time) error {
	f.touched++
	f.sessions[h] = account.RestoreSession(h, f.sessions[h].OwnerID(), f.sessions[h].CreatedAt(), at)
	return nil
}

func (f *fakeSessions) SignOut(_ context.Context, h account.TokenHash, _ string, _ time.Time) error {
	delete(f.sessions, h)
	return nil
}

func drawFake(text string) (QRCode, error) { return QRCode{Size: len(text), Path: "drawn"}, nil }

func newSessionFixture(t *testing.T, now *time.Time) (*SessionService, *fakeSessions, *fakeAccounts, *fakeHasher) {
	t.Helper()
	accounts, repo, hasher := newAccountFixture(now)
	inv, err := accounts.Invite(context.Background(), "ada@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	a, err := accounts.Accept(context.Background(), inv.Token, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	sessions := &fakeSessions{challenges: map[account.TokenHash]account.Challenge{}, recovery: map[account.TokenHash]bool{},
		sessions: map[account.TokenHash]account.Session{}, email: a.Email()}
	return NewSessionService(repo, sessions, hasher, drawFake, func() time.Time { return *now }), sessions, repo, hasher
}

// appCode is what an authenticator app would show for key. Written apart
// from the domain's code, so a mistake there is not repeated here.
func appCode(t *testing.T, key string, at time.Time) string {
	t.Helper()
	secret, err := base32.StdEncoding.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, secret)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(at.Unix()/30)))
	sum := mac.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[sum[19]&15:])&0x7fffffff%1000000)
}

var adaSignIn = SignIn{Email: "ada@example.com", Password: goodPassword, Address: "203.0.113.7"}

// enrol signs Ada in for the first time and returns her key.
func enrol(t *testing.T, svc *SessionService, now time.Time) (SignedIn, string) {
	t.Helper()
	p, err := svc.SignIn(context.Background(), adaSignIn)
	if err != nil || p.Setup == nil {
		t.Fatalf("SignIn = %+v, %v", p, err)
	}
	in, err := svc.EnterCode(context.Background(), EnterCode{Challenge: p.Challenge, Code: appCode(t, p.Setup.Key, now)})
	if err != nil {
		t.Fatal(err)
	}
	return in, p.Setup.Key
}

func TestSessionService_FirstSignInSetsUpTheSecondFactor(t *testing.T) {
	now := time.Now()
	svc, sessions, repo, _ := newSessionFixture(t, &now)
	ctx := context.Background()
	p, err := svc.SignIn(ctx, SignIn{Email: " Ada@example.com", Password: goodPassword, Address: "203.0.113.7"})
	if err != nil || p.Challenge == "" || p.Email != "ada@example.com" || p.Setup == nil || p.Setup.QR.Path != "drawn" {
		t.Fatalf("SignIn = %+v, %v", p, err)
	}
	id := repo.accounts["ada@example.com"].OwnerID()
	if a := sessions.attempts[0]; a.OwnerID != id || a.Address != "203.0.113.7" {
		t.Errorf("attempt = %+v", a)
	}
	// The password alone gives no access.
	if _, err := svc.Current(ctx, p.Challenge); !errors.Is(err, account.ErrSessionInvalid) || len(sessions.sessions) != 0 {
		t.Errorf("the challenge works as a session: %v", err)
	}
	in, err := svc.EnterCode(ctx, EnterCode{Challenge: p.Challenge, Code: appCode(t, p.Setup.Key, now), Address: "203.0.113.7"})
	if err != nil || in.Email != "ada@example.com" || len(in.RecoveryCodes) != 10 {
		t.Fatalf("EnterCode = %+v, %v", in, err)
	}
	got, err := svc.Current(ctx, in.Token)
	if err != nil || got.OwnerID != id || got.Email != "ada@example.com" || sessions.touched != 0 {
		t.Errorf("Current = %+v, %v", got, err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := svc.Current(ctx, in.Token); err != nil || sessions.touched != 1 {
		t.Errorf("after 2 h: %v, touched %d times", err, sessions.touched)
	}
	if err := svc.SignOut(ctx, in.Token, "203.0.113.7"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Current(ctx, in.Token); !errors.Is(err, account.ErrSessionInvalid) {
		t.Errorf("after signing out: %v", err)
	}
}

func TestSessionService_LaterSignIns(t *testing.T) {
	now := time.Now()
	svc, sessions, _, _ := newSessionFixture(t, &now)
	ctx := context.Background()
	first, key := enrol(t, svc, now)
	now = now.Add(time.Minute)

	p, err := svc.SignIn(ctx, adaSignIn)
	if err != nil || p.Setup != nil {
		t.Fatalf("the secret must never be shown again: %+v, %v", p, err)
	}
	second, err := svc.EnterCode(ctx, EnterCode{Challenge: p.Challenge, Code: appCode(t, key, now), PreviousToken: first.Token})
	if err != nil || second.RecoveryCodes != nil || second.Token == first.Token || len(sessions.sessions) != 1 {
		t.Errorf("second = %+v, %v; %d sessions, want 1 (the previous one ends)", second, err, len(sessions.sessions))
	}

	code := strings.ToLower(first.RecoveryCodes[3])
	for i, want := range []error{nil, account.ErrCodeInvalid} {
		p, _ := svc.SignIn(ctx, adaSignIn)
		if _, err := svc.EnterCode(ctx, EnterCode{Challenge: p.Challenge, Code: code}); !errors.Is(err, want) {
			t.Errorf("recovery code, use %d: %v", i+1, err)
		}
	}
}

func TestSessionService_EnterCodeRefused(t *testing.T) {
	now := time.Now()
	svc, sessions, _, _ := newSessionFixture(t, &now)
	ctx := context.Background()
	if _, err := svc.EnterCode(ctx, EnterCode{Challenge: "guess", Code: "123456"}); !errors.Is(err, account.ErrChallengeInvalid) || sessions.codeAttempts != 0 {
		t.Errorf("no challenge: %v", err)
	}
	p, _ := svc.SignIn(ctx, adaSignIn)
	if _, err := svc.EnterCode(ctx, EnterCode{Challenge: p.Challenge, Code: "nope"}); !errors.Is(err, account.ErrCodeInvalid) || sessions.codeAttempts != 1 {
		t.Errorf("wrong code: %v, %d attempts", err, sessions.codeAttempts)
	}
	sessions.refuseCode = &account.TooManyAttemptsError{RetryAfter: time.Minute}
	var wait *account.TooManyAttemptsError
	right := EnterCode{Challenge: p.Challenge, Code: appCode(t, p.Setup.Key, now)}
	if _, err := svc.EnterCode(ctx, right); !errors.As(err, &wait) {
		t.Errorf("a right code while waiting: %v", err)
	}
	sessions.refuseCode = nil
	now = now.Add(10 * time.Minute)
	right.Code = appCode(t, p.Setup.Key, now)
	if _, err := svc.EnterCode(ctx, right); !errors.Is(err, account.ErrChallengeInvalid) || sessions.codeAttempts != 1 {
		t.Errorf("after 10 minutes: %v, %d attempts", err, sessions.codeAttempts)
	}
	if len(sessions.sessions) != 0 {
		t.Error("a refusal started a session")
	}
}

func TestSessionService_ExpiredSession(t *testing.T) {
	now := time.Now()
	svc, sessions, _, _ := newSessionFixture(t, &now)
	in, _ := enrol(t, svc, now)
	now = now.Add(7 * 24 * time.Hour)
	if _, err := svc.Current(context.Background(), in.Token); !errors.Is(err, account.ErrSessionInvalid) || sessions.touched != 0 {
		t.Errorf("error = %v, touched = %d; an expired session must not come back", err, sessions.touched)
	}
}

// The three cases must be the same from outside: same error and same work.
func TestSessionService_RefusalsLookTheSame(t *testing.T) {
	now := time.Now()
	for name, req := range map[string]SignIn{
		"wrong password":  {Email: "ada@example.com", Password: "wrong"},
		"unknown e-mail":  {Email: "bia@example.com", Password: goodPassword},
		"disabled, right": {Email: "ada@example.com", Password: goodPassword},
	} {
		t.Run(name, func(t *testing.T) {
			svc, sessions, repo, hasher := newSessionFixture(t, &now)
			if name == "disabled, right" {
				repo.accounts["ada@example.com"] = repo.accounts["ada@example.com"].Disable(now)
			}
			_, err := svc.SignIn(context.Background(), req)
			if err != account.ErrCredentials { // the very same value, with nothing added
				t.Errorf("error = %v, want exactly ErrCredentials", err)
			}
			if hasher.verified != 1 || len(sessions.attempts) != 1 || len(sessions.challenges) != 0 {
				t.Errorf("verified %d, attempts %d, challenges %d; want 1, 1, 0", hasher.verified, len(sessions.attempts), len(sessions.challenges))
			}
		})
	}
}

func TestSessionService_WaitingCostsNothing(t *testing.T) {
	now := time.Now()
	svc, sessions, _, hasher := newSessionFixture(t, &now)
	sessions.refuse = &account.TooManyAttemptsError{RetryAfter: time.Minute}
	var wait *account.TooManyAttemptsError
	if _, err := svc.SignIn(context.Background(), adaSignIn); !errors.As(err, &wait) || hasher.verified != 0 {
		t.Errorf("error = %v, verified = %d", err, hasher.verified)
	}
	sessions.refuse = nil
	if _, err := svc.SignIn(context.Background(), SignIn{Email: "not an e-mail", Password: "x"}); err != account.ErrCredentials || len(sessions.attempts) != 0 {
		t.Errorf("malformed e-mail: %v", err)
	}
}

// A right password is no mistake, so nothing would make its owner wait: the
// same request sent many times would fill the queue everyone signs in through.
func TestSessionService_OnePasswordAtATime(t *testing.T) {
	now := time.Now()
	svc, sessions, _, hasher := newSessionFixture(t, &now)
	ctx := context.Background()
	in := SignIn{Email: "ada@example.com", Password: goodPassword, Address: "2001:db8:1:2::/64"}
	var same, elsewhere error
	hasher.during = func() {
		again := in
		again.Address = "2001:db8:1:3::/64" // the same connection has many of these
		_, same = svc.SignIn(ctx, again)
		again.Address = "203.0.113.7"
		_, elsewhere = svc.SignIn(ctx, again)
	}
	if _, err := svc.SignIn(ctx, in); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(same, account.ErrBusy) || len(sessions.attempts) != 2 {
		t.Errorf("at the same time: %v, %d attempts; want ErrBusy, not counted as a try", same, len(sessions.attempts))
	}
	// A stranger's requests must not keep the person out.
	if elsewhere != nil {
		t.Errorf("from elsewhere: %v", elsewhere)
	}
	if _, err := svc.SignIn(ctx, in); err != nil {
		t.Errorf("afterwards: %v", err)
	}
}
