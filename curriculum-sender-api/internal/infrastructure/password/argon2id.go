// Package password hashes passwords with Argon2id, which is slow and uses a
// lot of memory on purpose: whoever steals the database can try only a few
// guesses per second, even with graphics cards.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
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

// slots is how many hashes run at once. Each takes 64 MiB: without a limit, a
// burst of sign-ins would use up the server's memory.
var slots = make(chan struct{}, 2)

// waiting is the queue for a slot; when it is full, the next one is refused.
// It is longer than what one address may send before it has to wait (20
// mistakes, account.CheckAttempt), so a single address cannot fill it.
var waiting = make(chan struct{}, 32)

// Argon2id implements account.Hasher.
type Argon2id struct{}

// Hash returns the hash in the usual text format, which carries the
// parameters and the salt: they can change later without locking anyone out.
func (Argon2id) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	return inSlot(ctx, func() string { return encode(password, salt, current) })
}

// Verify reports whether password is the one behind hash. The error is only
// for a hash that cannot be read, a full queue (account.ErrBusy) or a ctx
// that ended, never for a wrong password. An empty hash matches nothing and takes just as long.
func (Argon2id) Verify(ctx context.Context, password, hash string) (bool, error) {
	if hash == "" {
		_, err := inSlot(ctx, func() string { return encode(password, make([]byte, saltSize), current) })
		return false, err
	}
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
	again, err := inSlot(ctx, func() string { return encode(password, salt, p) })
	if err != nil {
		return false, err
	}
	// Constant time: how long it takes says nothing about where they differ.
	return subtle.ConstantTimeCompare([]byte(again), []byte(hash)) == 1, nil
}

// inSlot runs fn when there is a free slot, or gives up when ctx ends or the
// queue is full. The channels are semaphores: sending takes a place,
// receiving gives it back.
func inSlot(ctx context.Context, fn func() string) (string, error) {
	select {
	case waiting <- struct{}{}:
	default: // makes the select not wait: no place, no queue
		return "", account.ErrBusy
	}
	select {
	case slots <- struct{}{}:
		<-waiting
		defer func() { <-slots }()
		return fn(), nil
	case <-ctx.Done():
		<-waiting
		return "", ctx.Err()
	}
}

func encode(password string, salt []byte, p params) string {
	// NFC: "ç" typed on one system can arrive as "c" + cedilla from another.
	key := argon2.IDKey(norm.NFC.Bytes([]byte(password)), salt, p.time, p.memory, p.threads, keySize)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.memory, p.time, p.threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}
