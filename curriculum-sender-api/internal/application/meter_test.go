package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// fakeLLM answers every port; during runs while the call is under way.
type fakeLLM struct {
	calls, checks int
	unpriced      bool
	spent         usage.Usage
	err           error
	during        func(ctx context.Context)
}

func (f *fakeLLM) run(ctx context.Context) (usage.Usage, error) {
	f.calls++
	if f.during != nil {
		f.during(ctx)
	}
	return f.spent, f.err
}

func (f *fakeLLM) Tailor(ctx context.Context, _ tailoring.Request) (tailoring.Result, error) {
	u, err := f.run(ctx)
	return tailoring.Result{Usage: u, JobTitle: "Dev"}, err
}
func (f *fakeLLM) WriteCoverLetter(ctx context.Context, _ tailoring.LetterRequest) (tailoring.LetterResult, error) {
	u, err := f.run(ctx)
	return tailoring.LetterResult{Usage: u}, err
}
func (f *fakeLLM) Explain(ctx context.Context, _ tailoring.ExplainRequest) (tailoring.Answer, error) {
	u, err := f.run(ctx)
	return tailoring.Answer{Usage: u}, err
}
func (f *fakeLLM) AskQuestions(ctx context.Context, _ tailoring.QuestionRequest) (tailoring.Questions, error) {
	u, err := f.run(ctx)
	return tailoring.Questions{Usage: u}, err
}
func (f *fakeLLM) Convert(ctx context.Context, _ []resume.Document) (resume.Resume, usage.Usage, error) {
	u, err := f.run(ctx)
	return resume.Resume{}, u, err
}
func (f *fakeLLM) Check(context.Context) error { f.checks++; return nil }
func (f *fakeLLM) PriceKnown() bool            { return !f.unpriced }
func (f *fakeLLM) Charge(u usage.Usage) int64 {
	if !u.CostKnown {
		return 777
	}
	return u.CostMicroUSD
}

type fakeLedger struct {
	limit    int64
	recorded map[owner.ID][]int64
	since    time.Time
	err      error
}

func (f *fakeLedger) Budget(ctx context.Context, since time.Time) (usage.Budget, error) {
	id, err := owner.FromContext(ctx)
	if err != nil || ctx.Err() != nil {
		return usage.Budget{}, errors.Join(err, ctx.Err())
	}
	f.since = since
	b := usage.Budget{Limit: f.limit}
	for _, c := range f.recorded[id] {
		b.Spent += c
	}
	return b, f.err
}

func (f *fakeLedger) Record(ctx context.Context, cost int64, _ time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	id, _ := owner.FromContext(ctx)
	f.recorded[id] = append(f.recorded[id], cost)
	return nil
}

func newMeter() (*Meter, *fakeLLM, *fakeLedger) {
	llm := &fakeLLM{spent: usage.Usage{Model: "m", OutputTokens: 1, CostMicroUSD: 60, CostKnown: true}}
	ledger := &fakeLedger{limit: 100, recorded: map[owner.ID][]int64{}}
	now := func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) }
	return NewMeter(llm, ledger, now), llm, ledger
}

// ports calls each use of the LLM: a port added later without the meter
// would not be in this list, but it could not be reached either, because the
// services only receive the Meter.
func ports(m *Meter) map[string]func(context.Context) error {
	return map[string]func(context.Context) error{
		"tailor": func(ctx context.Context) error { _, err := m.Tailor(ctx, tailoring.Request{}); return err },
		"letter": func(ctx context.Context) error {
			_, err := m.WriteCoverLetter(ctx, tailoring.LetterRequest{})
			return err
		},
		"chat": func(ctx context.Context) error { _, err := m.Explain(ctx, tailoring.ExplainRequest{}); return err },
		"questions": func(ctx context.Context) error {
			_, err := m.AskQuestions(ctx, tailoring.QuestionRequest{})
			return err
		},
		"import": func(ctx context.Context) error { _, _, err := m.Convert(ctx, nil); return err },
	}
}

func TestMeter_EveryPortStopsAtTheLimit(t *testing.T) {
	for name := range ports(nil) {
		m, llm, ledger := newMeter()
		ada, bia := owner.NewContext(context.Background(), "ada"), owner.NewContext(context.Background(), "bia")
		call := ports(m)[name]
		for i, want := range []error{nil, nil, usage.ErrLimitReached} { // 60, 120, refused
			if err := call(ada); !errors.Is(err, want) {
				t.Errorf("%s, call %d: %v, want %v", name, i+1, err, want)
			}
		}
		if llm.calls != 2 || len(ledger.recorded["ada"]) != 2 {
			t.Errorf("%s: %d calls, recorded %v", name, llm.calls, ledger.recorded)
		}
		if err := call(bia); err != nil {
			t.Errorf("%s: Ada's spending stopped Bia: %v", name, err)
		}
		if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !ledger.since.Equal(want) {
			t.Errorf("counted since %v", ledger.since)
		}
	}
}

// An answer that could not be used was billed too: without this, failures
// would be a way around the limit.
func TestMeter_FailedCallsCount(t *testing.T) {
	m, llm, ledger := newMeter()
	ada := owner.NewContext(context.Background(), "ada")
	llm.err = tailoring.ErrTailorFailed
	if _, err := m.Tailor(ada, tailoring.Request{}); !errors.Is(err, tailoring.ErrTailorFailed) {
		t.Errorf("error = %v", err)
	}
	llm.spent.CostKnown = false // another model answered, at an unknown price
	m.Tailor(ada, tailoring.Request{})
	if got := ledger.recorded["ada"]; len(got) != 2 || got[0] != 60 || got[1] != 777 {
		t.Errorf("recorded %v, want 60 and the ceiling", got)
	}
	// No answer at all (no network, no credit): nothing was spent.
	ledger.recorded["ada"] = nil
	llm.spent, llm.err = usage.Usage{}, upstream.ErrDown
	m.Tailor(ada, tailoring.Request{})
	if got := ledger.recorded["ada"]; len(got) != 0 {
		t.Errorf("recorded %v for a call without an answer", got)
	}
}

// Closing the page in the middle must not hide what was spent.
func TestMeter_LeavingDoesNotEscapeTheCount(t *testing.T) {
	m, llm, ledger := newMeter()
	ada, leave := context.WithCancel(owner.NewContext(context.Background(), "ada"))
	llm.during = func(ctx context.Context) {
		leave()
		if ctx.Err() != nil {
			t.Error("the call was interrupted")
		}
	}
	m.Tailor(ada, tailoring.Request{})
	if len(ledger.recorded["ada"]) != 1 {
		t.Errorf("recorded %v, want the call", ledger.recorded)
	}
	// But nothing new starts for someone who left (the second attempt).
	if _, err := m.Tailor(ada, tailoring.Request{}); !errors.Is(err, context.Canceled) || llm.calls != 1 {
		t.Errorf("after leaving: %v, %d calls", err, llm.calls)
	}
}

// Simultaneous calls would all be checked against the same spending.
func TestMeter_OneCallAtATimePerOwner(t *testing.T) {
	m, llm, _ := newMeter()
	ada, bia := owner.NewContext(context.Background(), "ada"), owner.NewContext(context.Background(), "bia")
	var second, other error
	llm.during = func(context.Context) {
		llm.during = nil
		_, second = m.Explain(ada, tailoring.ExplainRequest{})
		_, other = m.Tailor(bia, tailoring.Request{})
	}
	if _, err := m.Tailor(ada, tailoring.Request{}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(second, usage.ErrCallInProgress) || other != nil {
		t.Errorf("Ada's second = %v, Bia's = %v", second, other)
	}

	m2, llm2, _ := newMeter()
	llm2.during = func(context.Context) { panic("bug") }
	func() { defer func() { recover() }(); m2.Tailor(ada, tailoring.Request{}) }()
	llm2.during = nil
	if _, err := m2.Tailor(ada, tailoring.Request{}); err != nil {
		t.Errorf("after a panic the Owner stayed locked out: %v", err)
	}
}

func TestMeter_FailsClosed(t *testing.T) {
	ada := owner.NewContext(context.Background(), "ada")
	broken := errors.New("database down")
	for name, tt := range map[string]struct {
		ctx  context.Context
		set  func(*fakeLLM, *fakeLedger)
		want error
	}{
		"unknown price":     {ada, func(l *fakeLLM, _ *fakeLedger) { l.unpriced = true }, upstream.ErrPriceUnknown},
		"spending unknown":  {ada, func(_ *fakeLLM, l *fakeLedger) { l.err = broken }, broken},
		"nobody identified": {context.Background(), func(*fakeLLM, *fakeLedger) {}, owner.ErrMissing},
		"limit zero":        {ada, func(_ *fakeLLM, l *fakeLedger) { l.limit = 0 }, usage.ErrLimitReached},
	} {
		m, llm, ledger := newMeter()
		tt.set(llm, ledger)
		if _, err := m.Tailor(tt.ctx, tailoring.Request{}); !errors.Is(err, tt.want) || llm.calls != 0 {
			t.Errorf("%s: %v after %d calls, want %v", name, err, llm.calls, tt.want)
		}
		// The free check says the same, before the person fills anything in.
		if err := m.Check(tt.ctx); !errors.Is(err, tt.want) || llm.checks != 0 {
			t.Errorf("%s: Check = %v", name, err)
		}
	}
	m, llm, _ := newMeter()
	if err := m.Check(ada); err != nil || llm.checks != 1 || llm.calls != 0 {
		t.Errorf("Check = %v", err)
	}
}
