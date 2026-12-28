package password

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/account"
)

func TestHashAndVerify(t *testing.T) {
	var h Argon2id
	a, err := h.Hash(ctx, "cavalo bateria grampo")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.Hash(ctx, "cavalo bateria grampo")
	if a == b {
		t.Error("the same password must give different hashes (random salt)")
	}
	if !strings.HasPrefix(a, "$argon2id$v=19$m=65536,t=3,p=4$") || strings.Contains(a, "cavalo") {
		t.Errorf("unexpected format: %s", a)
	}
	if ok, err := h.Verify(ctx, "cavalo bateria grampo", a); !ok || err != nil {
		t.Errorf("right password: %v, %v", ok, err)
	}
	for _, wrong := range []string{"", "cavalo bateria grampO", "cavalo bateria grampo "} {
		if ok, err := h.Verify(ctx, wrong, a); ok || err != nil {
			t.Errorf("Verify(%q) = %v, %v; want false", wrong, ok, err)
		}
	}
}

// Some systems send "ç" as one character and others as "c" plus a cedilla:
// the same keys must open the account from any device.
func TestVerify_SamePasswordFromAnotherSystem(t *testing.T) {
	var h Argon2id
	hash, _ := h.Hash(ctx, "cora\u00e7\u00e3o valente")
	if ok, err := h.Verify(ctx, "corac\u0327a\u0303o valente", hash); !ok || err != nil {
		t.Errorf("= %v, %v; want true", ok, err)
	}
}

// Hashes made with other parameters still open: they are in the text.
func TestVerify_OtherParameters(t *testing.T) {
	old := encode("cavalo", []byte("0123456789abcdef"), params{memory: 1024, time: 1, threads: 1})
	if ok, err := (Argon2id{}).Verify(ctx, "cavalo", old); !ok || err != nil {
		t.Errorf("= %v, %v; want true", ok, err)
	}
}

// A damaged hash is an error, never a panic and never a match.
func TestVerify_DamagedHash(t *testing.T) {
	good, _ := Argon2id{}.Hash(ctx, "cavalo bateria")
	for _, bad := range []string{
		"x", "$2a$10$abc", strings.Replace(good, "t=3", "t=0", 1), strings.Replace(good, "p=4", "p=0", 1),
		strings.Replace(good, "m=65536", "m=999999999", 1), strings.Replace(good, "v=19", "v=16", 1),
		good[:strings.LastIndex(good, "$")+1], good + "!",
	} {
		if ok, err := (Argon2id{}).Verify(ctx, "cavalo bateria", bad); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v; want an error", bad, ok, err)
		}
	}
}

var ctx = context.Background()

// For an e-mail without an account: the same work, never a match.
func TestVerify_NoHash(t *testing.T) {
	for _, p := range []string{"", "cavalo bateria grampo"} {
		if ok, err := (Argon2id{}).Verify(ctx, p, ""); ok || err != nil {
			t.Errorf("Verify(%q, \"\") = %v, %v; want false", p, ok, err)
		}
	}
	timed := func(hash string) time.Duration {
		best := time.Hour
		for range 5 {
			start := time.Now()
			_, _ = Argon2id{}.Verify(ctx, "wrong password", hash)
			best = min(best, time.Since(start))
		}
		return best
	}
	good, _ := Argon2id{}.Hash(ctx, "cavalo bateria grampo")
	if with, without := timed(good), timed(""); without < with/2 {
		t.Errorf("without an account it takes %v, with one %v: the time tells them apart", without, with)
	}
}

// Each hash uses 64 MiB: when every slot is taken the next one waits, and
// gives up with its request.
func TestSlots(t *testing.T) {
	for range cap(slots) {
		slots <- struct{}{}
	}
	defer func() {
		for range cap(slots) {
			<-slots
		}
	}()
	short, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if _, err := (Argon2id{}).Hash(short, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Hash: error = %v", err)
	}
	if _, err := (Argon2id{}).Verify(short, "x", ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Verify: error = %v", err)
	}
}

// A full queue refuses at once: waiting without a limit would let a burst of
// requests hold everyone else's sign-in for as long as it lasts.
func TestQueueIsLimited(t *testing.T) {
	for range cap(waiting) {
		waiting <- struct{}{}
	}
	defer func() {
		for range cap(waiting) {
			<-waiting
		}
	}()
	short, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := (Argon2id{}).Hash(short, "x"); !errors.Is(err, account.ErrBusy) {
		t.Errorf("Hash: error = %v, want ErrBusy", err)
	}
	if ok, err := (Argon2id{}).Verify(short, "x", ""); ok || !errors.Is(err, account.ErrBusy) {
		t.Errorf("Verify = %v, %v; want ErrBusy", ok, err)
	}
}

// Whoever gets a slot, or gives up, leaves the queue.
func TestQueueEmptiesAgain(t *testing.T) {
	gone, cancel := context.WithCancel(ctx)
	cancel()
	for range cap(slots) {
		slots <- struct{}{}
	}
	for range cap(waiting) + 1 {
		if _, err := (Argon2id{}).Verify(gone, "x", ""); !errors.Is(err, context.Canceled) {
			t.Errorf("Verify: error = %v, want context.Canceled", err)
		}
	}
	for range cap(slots) {
		<-slots
	}
	if _, err := (Argon2id{}).Hash(ctx, "x"); err != nil || len(waiting) != 0 {
		t.Errorf("Hash: %v, %d still waiting", err, len(waiting))
	}
}
