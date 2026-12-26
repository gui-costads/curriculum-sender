package password

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	var h Argon2id
	a, err := h.Hash("cavalo bateria grampo")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.Hash("cavalo bateria grampo")
	if a == b {
		t.Error("the same password must give different hashes (random salt)")
	}
	if !strings.HasPrefix(a, "$argon2id$v=19$m=65536,t=3,p=4$") || strings.Contains(a, "cavalo") {
		t.Errorf("unexpected format: %s", a)
	}
	if ok, err := h.Verify("cavalo bateria grampo", a); !ok || err != nil {
		t.Errorf("right password: %v, %v", ok, err)
	}
	for _, wrong := range []string{"", "cavalo bateria grampO", "cavalo bateria grampo "} {
		if ok, err := h.Verify(wrong, a); ok || err != nil {
			t.Errorf("Verify(%q) = %v, %v; want false", wrong, ok, err)
		}
	}
}

// Some systems send "ç" as one character and others as "c" plus a cedilla:
// the same keys must open the account from any device.
func TestVerify_SamePasswordFromAnotherSystem(t *testing.T) {
	var h Argon2id
	hash, _ := h.Hash("cora\u00e7\u00e3o valente")
	if ok, err := h.Verify("corac\u0327a\u0303o valente", hash); !ok || err != nil {
		t.Errorf("= %v, %v; want true", ok, err)
	}
}

// Hashes made with other parameters still open: they are in the text.
func TestVerify_OtherParameters(t *testing.T) {
	old := encode("cavalo", []byte("0123456789abcdef"), params{memory: 1024, time: 1, threads: 1})
	if ok, err := (Argon2id{}).Verify("cavalo", old); !ok || err != nil {
		t.Errorf("= %v, %v; want true", ok, err)
	}
}

// A damaged hash is an error, never a panic and never a match.
func TestVerify_DamagedHash(t *testing.T) {
	good, _ := Argon2id{}.Hash("cavalo bateria")
	for _, bad := range []string{
		"", "x", "$2a$10$abc", strings.Replace(good, "t=3", "t=0", 1), strings.Replace(good, "p=4", "p=0", 1),
		strings.Replace(good, "m=65536", "m=999999999", 1), strings.Replace(good, "v=19", "v=16", 1),
		good[:strings.LastIndex(good, "$")+1], good + "!",
	} {
		if ok, err := (Argon2id{}).Verify("cavalo bateria", bad); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v; want an error", bad, ok, err)
		}
	}
}
