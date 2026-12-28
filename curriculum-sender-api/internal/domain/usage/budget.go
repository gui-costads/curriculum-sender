package usage

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrLimitReached: the Owner used up this month's Budget.
	ErrLimitReached = errors.New("the monthly spending limit was reached")
	// ErrCallInProgress: the Owner already has a call to the LLM under way.
	ErrCallInProgress = errors.New("another request to the LLM is in progress")
	ErrLimitInvalid   = errors.New("the limit must be an amount in dollars from 0 to 1000, with up to 2 decimals")
)

// DefaultMonthlyLimit is what an Owner may spend per month until whoever
// runs the server chooses another amount: one dollar, in millionths.
const DefaultMonthlyLimit int64 = 1_000_000

// Budget is what an Owner spent this month and may spend, in millionths of
// a dollar.
type Budget struct {
	Spent, Limit int64
}

// Check returns ErrLimitReached when no new call may start. What a call will
// cost is only known afterwards, so the last one can go over the limit.
func (b Budget) Check() error {
	if b.Spent >= b.Limit {
		return ErrLimitReached
	}
	return nil
}

// MonthStart is when the month of t began, in UTC like the Console's.
func MonthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

var dollarAmount = regexp.MustCompile(`^(\d{1,4})(?:[.,](\d{1,2}))?$`)

// ParseLimit reads an amount in dollars, like "2.50" or "2,50". It is strict
// ("1.234" could be a thousand or one) and has a ceiling that catches typos.
func ParseLimit(s string) (int64, error) {
	m := dollarAmount.FindStringSubmatch(s)
	if m == nil {
		return 0, ErrLimitInvalid
	}
	// At most six digits, by the pattern: neither can fail or overflow.
	dollars, _ := strconv.ParseInt(m[1], 10, 64)
	cents, _ := strconv.ParseInt((m[2] + strings.Repeat("0", 2))[:2], 10, 64)
	limit := dollars*1_000_000 + cents*10_000
	if limit > 1000*1_000_000 {
		return 0, ErrLimitInvalid
	}
	return limit, nil
}
