package account

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func email(t *testing.T, s string) Email {
	t.Helper()
	e, err := ParseEmail(s)
	if err != nil {
		t.Fatalf("ParseEmail(%q): %v", s, err)
	}
	return e
}

func TestParseEmail(t *testing.T) {
	if got := email(t, "  Ada@Example.COM "); got.String() != "ada@example.com" {
		t.Errorf("got %q, want it trimmed and in lower case", got)
	}
	for _, bad := range []string{"", "ada", "ada@", "@x.com", "Ada <ada@x.com>", `"a b"@x.com`, "a@x.com,b@x.com", "a@x.com\nBcc: b@x.com", strings.Repeat("a", 250) + "@x.com"} {
		if _, err := ParseEmail(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseEmail(%q) error = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestCheckPassword(t *testing.T) {
	e := email(t, "ada.lovelace@example.com")
	tests := []struct {
		name, password string
		ok             bool
	}{
		{"a phrase", "cavalo bateria grampo", true},
		{"exactly 12", "q7Zr!mB2xw9K", true},
		{"12 letters with accents count as 12", "çãõéíúâêôàüñ", true},
		{"11 is short", "q7Zr!mB2xw9", false},
		{"too long to hash", strings.Repeat("ab3 ", 33), false},
		{"common word plus digits", "Password12345", false},
		{"common word in Portuguese", "Senha@123456", false},
		{"common word with symbols around", "!!!qwertyuiop!!!", false},
		{"digits only", "123456789012", false},
		{"one character repeated", "aaaaaaaaaaaaaa", false},
		{"short piece repeated", "abc1abc1abc1abc1", false},
		{"the e-mail", "ada.lovelace@example.com", false},
		{"the e-mail's name plus digits", "Ada.Lovelace2026", false},
		{"the product's name", "curriculumsender1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckPassword(tt.password, e)
			if tt.ok && err != nil {
				t.Errorf("refused: %v", err)
			}
			if !tt.ok && !errors.Is(err, ErrInvalid) {
				t.Errorf("error = %v, want ErrInvalid", err)
			}
			if err != nil && strings.Contains(err.Error(), tt.password) {
				t.Errorf("the message shows the password: %v", err)
			}
		})
	}
}

func TestInvitation(t *testing.T) {
	inv, token := NewInvitation(email(t, "ada@example.com"), "", now)
	_, other := NewInvitation(email(t, "ada@example.com"), "", now)

	if len(token) < 43 || token == other {
		t.Errorf("token %q must have 256 random bits", token)
	}
	if inv.TokenHash() != HashToken(token) || strings.Contains(string(inv.tokenHash[:]), token) {
		t.Error("the invitation must keep only the token's hash")
	}
	if err := inv.Check(now.Add(48*time.Hour - time.Second)); err != nil {
		t.Errorf("before 48 h: %v", err)
	}
	if err := inv.Check(now.Add(48 * time.Hour)); !errors.Is(err, ErrInvitationInvalid) {
		t.Errorf("after 48 h: error = %v, want ErrInvitationInvalid", err)
	}
}

func TestInvitation_Accept(t *testing.T) {
	// A new person gets a new Owner.
	inv, _ := NewInvitation(email(t, "bia@example.com"), "", now)
	a, err := inv.Accept("hash", now)
	if err != nil || a.OwnerID() == "" || a.Email() != inv.Email() || a.PasswordHash() != "hash" || !a.Active() {
		t.Errorf("Accept = %+v, %v", a, err)
	}
	// An invitation tied to existing data keeps that Owner.
	id := owner.NewID()
	inv, _ = NewInvitation(email(t, "ada@example.com"), id, now)
	if a, err := inv.Accept("hash", now); err != nil || a.OwnerID() != id {
		t.Errorf("Accept = %v, %v; want Owner %v", a.OwnerID(), err, id)
	}
	if _, err := inv.Accept("hash", now.Add(72*time.Hour)); !errors.Is(err, ErrInvitationInvalid) {
		t.Errorf("expired: error = %v", err)
	}
	if _, err := inv.Accept("", now); err == nil {
		t.Error("an account without a password hash must not exist")
	}
}

func TestAccount_DisableAndEnable(t *testing.T) {
	inv, _ := NewInvitation(email(t, "ada@example.com"), "", now)
	a, _ := inv.Accept("hash", now)
	off := a.Disable(now)
	if off.Active() || !a.Active() {
		t.Error("Disable must return a disabled copy")
	}
	if again := off.Disable(now.Add(time.Hour)); !again.DisabledAt().Equal(now) {
		t.Error("disabling twice must keep the first date")
	}
	if !off.Enable().Active() {
		t.Error("Enable must bring the account back")
	}
}
