// Package password hashes passwords with Argon2id, which is slow and uses a
// lot of memory on purpose: whoever steals the database can try only a few
// guesses per second, even with graphics cards.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

type params struct {
	memory  uint32 // KiB
	time    uint32 // passes over the memory
	threads uint8
}

// current is the second recommended option of RFC 9106 (64 MiB, 3 passes).
var current = params{memory: 64 * 1024, time: 3, threads: 4}

const (
	saltSize = 16
	keySize  = 32
	// maxMemory bounds what a stored hash can ask for (KiB).
	maxMemory = 1024 * 1024
)

// ErrDamagedHash: the stored text is not a hash we can check.
var ErrDamagedHash = errors.New("the stored password hash cannot be read")

// Argon2id implements account.Hasher.
type Argon2id struct{}

// Hash returns the hash in the usual text format, which carries the
// parameters and the salt: they can change later without locking anyone out.
func (Argon2id) Hash(password string) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return encode(password, salt, current), nil
}

// Verify reports whether password is the one behind hash. The error is only
// for a hash that cannot be read, never for a wrong password.
func (Argon2id) Verify(password, hash string) (bool, error) {
	parts := strings.Split(hash, "$") // "", argon2id, v=, m=,t=,p=, salt, key
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, ErrDamagedHash
	}
	var p params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false, ErrDamagedHash
	}
	// argon2 panics with zero passes or threads.
	if p.memory == 0 || p.memory > maxMemory || p.time == 0 || p.threads == 0 {
		return false, ErrDamagedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrDamagedHash
	}
	if key, err := base64.RawStdEncoding.DecodeString(parts[5]); err != nil || len(key) != keySize {
		return false, ErrDamagedHash
	}
	// Constant time: how long it takes says nothing about where they differ.
	return subtle.ConstantTimeCompare([]byte(encode(password, salt, p)), []byte(hash)) == 1, nil
}

func encode(password string, salt []byte, p params) string {
	// NFC: "ç" typed on one system can arrive as "c" + cedilla from another.
	key := argon2.IDKey(norm.NFC.Bytes([]byte(password)), salt, p.time, p.memory, p.threads, keySize)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}
