package account

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	issuer        = "Curriculum Sender" // the name shown in the authenticator app
	secretBytes   = 20                  // what RFC 4226 recommends
	stepSeconds   = 30
	codeTolerance = 1 // steps before and after now: clocks differ, typing takes time
	recoveryCodes = 10
	recoveryBytes = 10 // 80 random bits: nothing to guess, so a fast hash is enough
)

// ErrCodeInvalid covers a wrong, expired or already used code.
var ErrCodeInvalid = errors.New("the code is not valid")

var base32Text = base32.StdEncoding.WithPadding(base32.NoPadding)

// SecondFactor is the secret shared with an authenticator app, which makes a
// new code from it every 30 seconds (TOTP, RFC 6238). It is an immutable
// value: Use returns a new one.
type SecondFactor struct {
	secret   []byte
	lastStep int64 // the 30-second step of the last code used
}

func NewSecondFactor() SecondFactor {
	secret := make([]byte, secretBytes)
	_, _ = rand.Read(secret) // never returns an error (Go ≥ 1.24)
	return SecondFactor{secret: secret}
}

// RestoreSecondFactor rebuilds a stored one.
func RestoreSecondFactor(secret []byte, lastStep int64) SecondFactor {
	return SecondFactor{secret: secret, lastStep: lastStep}
}

func (f SecondFactor) Secret() []byte  { return f.secret }
func (f SecondFactor) LastStep() int64 { return f.lastStep }

// Key is the secret as people type it into the app.
func (f SecondFactor) Key() string { return base32Text.EncodeToString(f.secret) }

// URI is what the QR code says, in the format authenticator apps read.
func (f SecondFactor) URI(e Email) string {
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + e.String()}
	// PathEscape and not Encode: some apps show the "+" of a query as it is.
	u.RawQuery = "secret=" + f.Key() + "&issuer=" + url.PathEscape(issuer)
	return u.String()
}

// Use checks a code of the app. The result remembers it, so the same code,
// or an older one, does not work again.
func (f SecondFactor) Use(code string, now time.Time) (SecondFactor, error) {
	if len(f.secret) == 0 { // anyone can compute the codes of an empty secret
		return SecondFactor{}, ErrCodeInvalid
	}
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	current := now.Unix() / stepSeconds
	for step := current - codeTolerance; step <= current+codeTolerance; step++ {
		// hmac.Equal takes the same time wherever the first difference is.
		if step > f.lastStep && hmac.Equal([]byte(f.codeAt(step)), []byte(code)) {
			f.lastStep = step
			return f, nil
		}
	}
	return SecondFactor{}, ErrCodeInvalid
}

// Answer checks a code of the app or a recovery code. Whether a recovery
// code exists is known only when it is spent, by the repository.
func (f SecondFactor) Answer(code string, now time.Time) (SecondStep, error) {
	if hash, ok := parseRecoveryCode(code); ok {
		return SecondStep{Factor: f, SpentCode: &hash}, nil
	}
	used, err := f.Use(code, now)
	return SecondStep{Factor: used}, err
}

// codeAt is RFC 4226: 31 bits of an HMAC, as 6 digits. SHA-1 is what every
// app supports; its known weakness (collisions) does not affect HMAC.
func (f SecondFactor) codeAt(step int64) string {
	mac := hmac.New(sha1.New, f.secret)
	_ = binary.Write(mac, binary.BigEndian, step) // writing to a hash never fails
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff%1_000_000)
}

// NewRecoveryCodes returns the codes to show, only this once, and the hashes
// to keep. Each one replaces the app a single time.
func NewRecoveryCodes() (codes []string, hashes []TokenHash) {
	for range recoveryCodes {
		var b [recoveryBytes]byte
		_, _ = rand.Read(b[:])
		s := base32Text.EncodeToString(b[:])
		codes = append(codes, s[:4]+"-"+s[4:8]+"-"+s[8:12]+"-"+s[12:])
		hashes = append(hashes, HashToken(s))
	}
	return codes, hashes
}

// parseRecoveryCode reports whether s looks like a recovery code, however it
// was typed, and its hash.
func parseRecoveryCode(s string) (TokenHash, bool) {
	s = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
	if b, err := base32Text.DecodeString(s); err != nil || len(b) != recoveryBytes {
		return TokenHash{}, false
	}
	return HashToken(s), true
}
