package account

import (
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
)

const day = 24 * time.Hour

func TestSession_Expires(t *testing.T) {
	id := owner.NewID()
	s, token := NewSession(id, now)
	if s.TokenHash() != HashToken(token) || len(token) != 43 || s.OwnerID() != id {
		t.Fatalf("session = %+v", s)
	}
	tests := []struct {
		name         string
		lastUsed, at time.Duration // since it was created
		alive        bool
	}{
		{"new", 0, 0, true},
		{"almost 7 days unused", 0, 7*day - time.Second, true},
		{"7 days unused", 0, 7 * day, false},
		{"used on the way", 6 * day, 12 * day, true},
		{"30 days, even in daily use", 30*day - time.Hour, 30 * day, false},
	}
	for _, tt := range tests {
		s := RestoreSession(s.TokenHash(), id, now, now.Add(tt.lastUsed))
		if err := s.Check(now.Add(tt.at)); (err == nil) != tt.alive || (err != nil && !errors.Is(err, ErrSessionInvalid)) {
			t.Errorf("%s: Check = %v, want alive = %v", tt.name, err, tt.alive)
		}
	}
}

// Writing on every request would be a waste: once an hour is precise enough.
func TestSession_NeedsTouch(t *testing.T) {
	s, _ := NewSession(owner.NewID(), now)
	if s.NeedsTouch(now.Add(59*time.Minute)) || !s.NeedsTouch(now.Add(time.Hour)) {
		t.Error("want one update per hour")
	}
}

func TestCheckAttempt(t *testing.T) {
	const none = time.Duration(0)
	tests := []struct {
		name                     string
		person, address, network int
		wait                     time.Duration
	}{
		{"first try", 0, 0, 0, none},
		{"4 mistakes", 4, 4, 4, none},
		{"5 mistakes", 5, 5, 5, 30 * time.Second},
		{"6 mistakes", 6, 6, 6, time.Minute},
		{"9 mistakes", 9, 9, 9, 8 * time.Minute},
		{"10 mistakes", 10, 10, 10, 15 * time.Minute},
		{"never more than 15 minutes", 100000, 100000, 100000, 15 * time.Minute},
		{"many e-mails from one address", 1, 19, 19, none},
		{"too many e-mails from one address", 1, 20, 20, 30 * time.Second},
		{"many addresses of one network", 1, 1, 59, none},
		{"too many addresses of one network", 1, 1, 60, 30 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			person, address, network := Failures{tt.person, now}, Failures{tt.address, now}, Failures{tt.network, now}
			err := CheckAttempt(person, address, network, now)
			var wait *TooManyAttemptsError
			if tt.wait == none {
				if err != nil {
					t.Errorf("refused: %v", err)
				}
				return
			}
			if !errors.As(err, &wait) || wait.RetryAfter != tt.wait {
				t.Fatalf("error = %v, want a wait of %v", err, tt.wait)
			}
			if err := CheckAttempt(person, address, network, now.Add(tt.wait)); err != nil {
				t.Errorf("after waiting: %v (never a permanent block)", err)
			}
		})
	}
}

// Whoever has an IPv6 /48 has 65,536 different /64: they also count together.
func TestNewAttempt_Network(t *testing.T) {
	for address, want := range map[string]string{
		"203.0.113.7":       "203.0.113.7",
		"2001:db8:1:2::/64": "2001:db8:1::/48",
		"2001:db8:1:3::/64": "2001:db8:1::/48",
		"unknown":           "unknown",
	} {
		if got := NewAttempt(Email{}, "", address, now).Network; got != want {
			t.Errorf("network of %s = %s, want %s", address, got, want)
		}
	}
}
