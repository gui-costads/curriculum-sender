package tailoring

// Usage is what generating a TailoredResume consumed at the LLM: tokens
// and the estimated cost, summed over every call (the new attempt after
// Fabrication costs money too). Informative only: it never decides
// anything about the resume.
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
