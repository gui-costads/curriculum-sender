// Package usage records what calls to the LLM consumed: tokens and the
// estimated cost. Informative only: it never decides anything about a
// resume. Its own package because both tailoring (a TailoredResume keeps
// its usage) and the resume import use it, and tailoring already imports
// resume.
package usage

// Usage is what one generation or import consumed at the LLM, summed over
// every call (the new attempt after Fabrication costs money too).
//
// The cost is in millionths of a dollar (an integer: float sums drift) and
// is computed by the adapter that knows the provider's prices, at the time
// of the call — the price paid then, even if prices change later.
type Usage struct {
	Model        string // the model that wrote the saved answer
	InputTokens  int64
	OutputTokens int64
	CostMicroUSD int64
	CostKnown    bool // false when a model's price was unknown
}

// Add sums two usages. The zero Usage means "nothing yet", so a loop can
// start from it; once one part has an unknown cost, the total is unknown.
func (u Usage) Add(o Usage) Usage {
	if u == (Usage{}) {
		return o
	}
	sum := Usage{
		Model:        o.Model,
		InputTokens:  u.InputTokens + o.InputTokens,
		OutputTokens: u.OutputTokens + o.OutputTokens,
	}
	if u.CostKnown && o.CostKnown {
		sum.CostMicroUSD = u.CostMicroUSD + o.CostMicroUSD
		sum.CostKnown = true
	}
	return sum
}

// MonthlyTotal is what the LLM cost in one calendar month (UTC, like the
// Console's monthly spend), adding up generations and imports.
type MonthlyTotal struct {
	Month                     string // YYYY-MM
	Generations, Imports      int
	CoverLetters              int
	ChatAnswers               int
	QuestionRounds            int // asked before tailoring
	InputTokens, OutputTokens int64
	CostMicroUSD              int64 // sum of the known costs
	// UnknownCost counts the entries whose cost is not in CostMicroUSD: an
	// unknown price, or a generation saved before usage was recorded.
	UnknownCost int
}
