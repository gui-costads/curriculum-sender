package resume

import (
	"errors"
	"testing"
)

func TestParseYearMonth_Valid(t *testing.T) {
	ym, err := ParseYearMonth("2024-03")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := ym.String(); got != "2024-03" {
		t.Errorf("String() = %q, want %q", got, "2024-03")
	}
}

func TestParseYearMonth_Invalid(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"month 13", "2024-13"},
		{"month 00", "2024-00"},
		{"month without leading zero", "2024-3"},
		{"two-digit year", "24-03"},
		{"wrong separator", "2024/03"},
		{"full date", "2024-03-10"},
		{"letters", "abcd-ef"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseYearMonth(tt.input)
			if !errors.Is(err, ErrInvalidYearMonth) {
				t.Errorf("ParseYearMonth(%q) error = %v, want ErrInvalidYearMonth", tt.input, err)
			}
		})
	}
}

func TestYearMonth_IsZero(t *testing.T) {
	if !(YearMonth{}).IsZero() {
		t.Error("zero value IsZero() = false, want true")
	}
	ym, _ := ParseYearMonth("2024-03")
	if ym.IsZero() {
		t.Error("parsed value IsZero() = true, want false")
	}
	if got := (YearMonth{}).String(); got != "" {
		t.Errorf("zero value String() = %q, want empty", got)
	}
}

func TestYearMonth_Before(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"2023-12", "2024-01", true},
		{"2024-01", "2024-02", true},
		{"2024-02", "2024-01", false},
		{"2024-01", "2024-01", false},
	}
	for _, tt := range tests {
		t.Run(tt.a+"<"+tt.b, func(t *testing.T) {
			a, _ := ParseYearMonth(tt.a)
			b, _ := ParseYearMonth(tt.b)
			if got := a.Before(b); got != tt.want {
				t.Errorf("%s.Before(%s) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
