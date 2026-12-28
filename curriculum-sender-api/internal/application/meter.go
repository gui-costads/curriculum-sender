package application

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/owner"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/upstream"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// LLM is everything the use cases ask of the LLM (llm.Claude), plus what the
// Meter needs to know about prices.
type LLM interface {
	tailoring.Tailor
	tailoring.CoverLetterWriter
	tailoring.Explainer
	tailoring.Questioner
	resume.Converter
	// Check confirms, for free, that the LLM can be called.
	Check(ctx context.Context) error
	// PriceKnown says whether the configured model's calls can be priced.
	PriceKnown() bool
	// Charge is what a call counts against the limit: its cost or, when
	// unknown, more than it can have cost.
	Charge(u usage.Usage) int64
}

// Ledger keeps one entry per paid call, whether its answer was useful or not.
type Ledger interface {
	// Budget is what the Owner spent since then, and their limit.
	Budget(ctx context.Context, since time.Time) (usage.Budget, error)
	Record(ctx context.Context, costMicroUSD int64, at time.Time) error
}

// Meter stands in front of the LLM and enforces each Owner's monthly limit,
// one call at a time. It implements the same ports as the LLM, so the
// services work the same and, receiving only the Meter, cannot skip it.
type Meter struct {
	llm    LLM
	ledger Ledger
	now    func() time.Time

	mu      sync.Mutex // guards running
	running map[owner.ID]bool
}

func NewMeter(llm LLM, ledger Ledger, now func() time.Time) *Meter {
	return &Meter{llm: llm, ledger: ledger, now: now, running: map[owner.ID]bool{}}
}

// The Meter offers the ports it wraps.
var (
	_ tailoring.Tailor            = (*Meter)(nil)
	_ tailoring.CoverLetterWriter = (*Meter)(nil)
	_ tailoring.Explainer         = (*Meter)(nil)
	_ tailoring.Questioner        = (*Meter)(nil)
	_ resume.Converter            = (*Meter)(nil)
)

func (m *Meter) Tailor(ctx context.Context, req tailoring.Request) (tailoring.Result, error) {
	return metered(ctx, m, func(ctx context.Context) (tailoring.Result, usage.Usage, error) {
		r, err := m.llm.Tailor(ctx, req)
		return r, r.Usage, err
	})
}

func (m *Meter) WriteCoverLetter(ctx context.Context, req tailoring.LetterRequest) (tailoring.LetterResult, error) {
	return metered(ctx, m, func(ctx context.Context) (tailoring.LetterResult, usage.Usage, error) {
		r, err := m.llm.WriteCoverLetter(ctx, req)
		return r, r.Usage, err
	})
}

func (m *Meter) Explain(ctx context.Context, req tailoring.ExplainRequest) (tailoring.Answer, error) {
	return metered(ctx, m, func(ctx context.Context) (tailoring.Answer, usage.Usage, error) {
		a, err := m.llm.Explain(ctx, req)
		return a, a.Usage, err
	})
}

func (m *Meter) AskQuestions(ctx context.Context, req tailoring.QuestionRequest) (tailoring.Questions, error) {
	return metered(ctx, m, func(ctx context.Context) (tailoring.Questions, usage.Usage, error) {
		q, err := m.llm.AskQuestions(ctx, req)
		return q, q.Usage, err
	})
}

func (m *Meter) Convert(ctx context.Context, docs []resume.Document) (resume.Resume, usage.Usage, error) {
	var spent usage.Usage
	draft, err := metered(ctx, m, func(ctx context.Context) (r resume.Resume, _ usage.Usage, err error) {
		r, spent, err = m.llm.Convert(ctx, docs)
		return r, spent, err
	})
	return draft, spent, err
}

// Check says, without spending, whether a call would be accepted now.
func (m *Meter) Check(ctx context.Context) error {
	if err := m.allow(ctx); err != nil {
		return err
	}
	return m.llm.Check(ctx)
}

// allow fails closed: without a price, an Owner or the month's spending,
// nothing is called.
func (m *Meter) allow(ctx context.Context) error {
	if !m.llm.PriceKnown() {
		return upstream.ErrPriceUnknown
	}
	budget, err := m.ledger.Budget(ctx, usage.MonthStart(m.now()))
	if err != nil {
		return err
	}
	return budget.Check()
}

// metered runs one call to the LLM within the Owner's limit. It is a function
// because methods cannot have type parameters in Go.
func metered[T any](ctx context.Context, m *Meter, call func(context.Context) (T, usage.Usage, error)) (T, error) {
	var none T
	id, err := owner.FromContext(ctx)
	if err != nil {
		return none, err
	}
	// One at a time: simultaneous calls would all be checked against the same
	// spending. Refused, not queued: a second click would be paid for too.
	if !m.start(id) {
		return none, usage.ErrCallInProgress
	}
	defer m.finish(id)
	if err := m.allow(ctx); err != nil {
		return none, err
	}

	// Once sent, the call goes to its end even if the person leaves: an
	// interrupted one may be billed without telling how much, so leaving
	// would be a way around the limit.
	ctx = context.WithoutCancel(ctx)
	result, spent, err := call(ctx)
	if spent != (usage.Usage{}) { // zero: there was no answer to pay for
		if err := m.ledger.Record(ctx, m.llm.Charge(spent), m.now()); err != nil {
			// The answer was paid for: losing it too would not help.
			slog.ErrorContext(ctx, "could not record a call to the LLM: it does not count towards the limit", "error", err)
		}
	}
	return result, err
}

// start takes the Owner's turn; false when they have a call under way. In
// memory: it holds for one running API, which is how this is installed.
func (m *Meter) start(id owner.ID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running[id] {
		return false
	}
	m.running[id] = true
	return true
}

func (m *Meter) finish(id owner.ID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.running, id)
}
