package resume

import (
	"fmt"
	"time"
)

// ErrInvalidYearMonth is returned when a date is not in the YYYY-MM format.
var ErrInvalidYearMonth = ruleViolation("invalid year-month, expected YYYY-MM")

// YearMonth is a value object for the month-precision dates used in a resume.
// Its fields are unexported so a YearMonth can only be built by ParseYearMonth,
// which guarantees it is always valid.
type YearMonth struct {
	year  int
	month time.Month
}

// ParseYearMonth parses a "YYYY-MM" string, e.g. "2024-03".
func ParseYearMonth(s string) (YearMonth, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return YearMonth{}, fmt.Errorf("%w: %q", ErrInvalidYearMonth, s)
	}
	return YearMonth{year: t.Year(), month: t.Month()}, nil
}

// Before reports whether ym is strictly earlier than other.
func (ym YearMonth) Before(other YearMonth) bool {
	if ym.year != other.year {
		return ym.year < other.year
	}
	return ym.month < other.month
}

// IsZero reports whether ym is the zero value, used for optional dates
// ("not informed"), the same convention as time.Time.IsZero.
func (ym YearMonth) IsZero() bool { return ym == YearMonth{} }

// String formats the value back to "YYYY-MM", or "" for the zero value.
func (ym YearMonth) String() string {
	if ym.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d", ym.year, ym.month)
}
