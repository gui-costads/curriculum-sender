package resume

import (
	"errors"
	"fmt"
	"time"
)

// ErrInvalidYearMonth is returned when a date is not in the YYYY-MM format.
var ErrInvalidYearMonth = errors.New("invalid year-month, expected YYYY-MM")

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

// String formats the value back to "YYYY-MM".
func (ym YearMonth) String() string {
	return fmt.Sprintf("%04d-%02d", ym.year, ym.month)
}
