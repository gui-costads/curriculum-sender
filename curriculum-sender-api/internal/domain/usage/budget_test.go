package usage

import (
	"errors"
	"testing"
	"time"
)

func TestBudget_Check(t *testing.T) {
	for _, tt := range []struct {
		name         string
		spent, limit int64
		ok           bool
	}{
		{"nothing spent", 0, DefaultMonthlyLimit, true},
		{"almost there", 999_999, 1_000_000, true},
		{"exactly the limit", 1_000_000, 1_000_000, false},
		{"over", 1_000_001, 1_000_000, false},
		{"limit zero blocks everything", 0, 0, false},
	} {
		err := Budget{Spent: tt.spent, Limit: tt.limit}.Check()
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, ErrLimitReached)) {
			t.Errorf("%s: %v, want ok = %v", tt.name, err, tt.ok)
		}
	}
}

// UTC, like the Console: 22h of the 31st in Brazil is already the next month.
func TestMonthStart(t *testing.T) {
	brazil := time.FixedZone("BRT", -3*60*60)
	got := MonthStart(time.Date(2026, 12, 31, 22, 0, 0, 0, brazil))
	if want := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("MonthStart = %v, want %v", got, want)
	}
}

func TestParseLimit(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "1": 1_000_000, "2.5": 2_500_000, "2,50": 2_500_000, "0.05": 50_000, "1000": 1_000_000_000} {
		if got, err := ParseLimit(in); err != nil || got != want {
			t.Errorf("ParseLimit(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-1", "+1", "1.234", "1.", ".5", "1000.01", "99999999999999999999", "1e3", "US$ 1", "NaN"} {
		if got, err := ParseLimit(in); !errors.Is(err, ErrLimitInvalid) {
			t.Errorf("ParseLimit(%q) = %d, %v; want ErrLimitInvalid", in, got, err)
		}
	}
}
