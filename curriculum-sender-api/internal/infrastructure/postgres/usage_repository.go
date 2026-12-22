package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// UsageRepository keeps what imports cost and adds up the LLM spend per
// month (generations come from tailored_resumes).
type UsageRepository struct {
	db *pgxpool.Pool
}

func NewUsageRepository(db *pgxpool.Pool) *UsageRepository {
	return &UsageRepository{db: db}
}

func (r *UsageRepository) SaveImport(ctx context.Context, u usage.Usage, at time.Time) error {
	return r.save(ctx, "import_usages", u, at)
}

// SaveChat records what one chat answer cost.
func (r *UsageRepository) SaveChat(ctx context.Context, u usage.Usage, at time.Time) error {
	return r.save(ctx, "chat_usages", u, at)
}

// SaveQuestions records what one round of questions cost.
func (r *UsageRepository) SaveQuestions(ctx context.Context, u usage.Usage, at time.Time) error {
	return r.save(ctx, "question_usages", u, at)
}

// save inserts into one of the usage-only tables. table is one of our
// constants, never input: identifiers cannot be SQL parameters.
func (r *UsageRepository) save(ctx context.Context, table string, u usage.Usage, at time.Time) error {
	var cost *int64
	if u.CostKnown {
		cost = &u.CostMicroUSD
	}
	_, err := r.db.Exec(ctx,
		`INSERT INTO `+table+` (created_at, usage_model, input_tokens, output_tokens, cost_micro_usd)
		 VALUES ($1, $2, $3, $4, $5)`,
		at.UTC(), u.Model, u.InputTokens, u.OutputTokens, cost)
	if err != nil {
		return fmt.Errorf("saving usage in %s: %w", table, err)
	}
	return nil
}

// monthlyTotalsSQL groups everything paid for by UTC month, most recent first. A generation saved before usage was recorded has NULL tokens and
// cost: it counts as a generation whose cost is unknown.
const monthlyTotalsSQL = `
WITH entries AS (
    SELECT created_at, 'generation' AS kind, input_tokens, output_tokens, cost_micro_usd FROM tailored_resumes
    UNION ALL
    SELECT created_at, 'import', input_tokens, output_tokens, cost_micro_usd FROM import_usages
    UNION ALL
    SELECT created_at, 'letter', input_tokens, output_tokens, cost_micro_usd FROM cover_letters
    UNION ALL
    SELECT created_at, 'chat', input_tokens, output_tokens, cost_micro_usd FROM chat_usages
    UNION ALL
    SELECT created_at, 'questions', input_tokens, output_tokens, cost_micro_usd FROM question_usages
)
SELECT to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM') AS month,
       count(*) FILTER (WHERE kind = 'generation'),
       count(*) FILTER (WHERE kind = 'import'),
       count(*) FILTER (WHERE kind = 'letter'),
       count(*) FILTER (WHERE kind = 'chat'),
       count(*) FILTER (WHERE kind = 'questions'),
       coalesce(sum(input_tokens), 0)::bigint,
       coalesce(sum(output_tokens), 0)::bigint,
       coalesce(sum(cost_micro_usd), 0)::bigint,
       count(*) FILTER (WHERE cost_micro_usd IS NULL)
FROM entries
GROUP BY month
ORDER BY month DESC`

func (r *UsageRepository) MonthlyTotals(ctx context.Context) ([]usage.MonthlyTotal, error) {
	rows, err := r.db.Query(ctx, monthlyTotalsSQL)
	if err != nil {
		return nil, fmt.Errorf("reading monthly usage: %w", err)
	}
	defer rows.Close()
	var totals []usage.MonthlyTotal
	for rows.Next() {
		var m usage.MonthlyTotal
		if err := rows.Scan(&m.Month, &m.Generations, &m.Imports, &m.CoverLetters, &m.ChatAnswers, &m.QuestionRounds, &m.InputTokens, &m.OutputTokens, &m.CostMicroUSD, &m.UnknownCost); err != nil {
			return nil, fmt.Errorf("reading monthly usage: %w", err)
		}
		totals = append(totals, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading monthly usage: %w", err)
	}
	return totals, nil
}
