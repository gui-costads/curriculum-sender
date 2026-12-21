package postgres

import "github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"

// usageColumns maps a usage to its four nullable columns (usage_model,
// input_tokens, output_tokens, cost_micro_usd): all NULL when there is no
// usage, the cost alone NULL when the price was unknown.
func usageColumns(u usage.Usage, ok bool) (model *string, input, output, cost *int64) {
	if !ok {
		return nil, nil, nil, nil
	}
	model, input, output = &u.Model, &u.InputTokens, &u.OutputTokens
	if u.CostKnown {
		cost = &u.CostMicroUSD
	}
	return model, input, output, cost
}

// usageFromColumns is the way back; the zero Usage when none was recorded.
func usageFromColumns(model *string, input, output, cost *int64) usage.Usage {
	if model == nil || input == nil || output == nil {
		return usage.Usage{}
	}
	u := usage.Usage{Model: *model, InputTokens: *input, OutputTokens: *output}
	if cost != nil {
		u.CostMicroUSD, u.CostKnown = *cost, true
	}
	return u
}
