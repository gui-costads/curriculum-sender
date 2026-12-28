package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO `+table+` (owner_id, created_at, usage_model, input_tokens, output_tokens, cost_micro_usd)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			ownerID, at.UTC(), u.Model, u.InputTokens, u.OutputTokens, cost)
		return err
	})
	if err != nil {
		return fmt.Errorf("saving usage in %s: %w", table, err)
	}
	return nil
}

// Budget reads what the Owner spent since then and their limit.
func (r *UsageRepository) Budget(ctx context.Context, since time.Time) (usage.Budget, error) {
	b := usage.Budget{Limit: usage.DefaultMonthlyLimit}
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		var limit *int64
		if err := tx.QueryRow(ctx, `
			SELECT monthly_limit_micro_usd,
			       (SELECT coalesce(sum(cost_micro_usd), 0)::bigint FROM llm_calls WHERE owner_id = $1 AND created_at >= $2)
			  FROM accounts WHERE owner_id = $1`, ownerID, since.UTC()).Scan(&limit, &b.Spent); err != nil {
			return err
		}
		if limit != nil {
			b.Limit = *limit
		}
		return nil
	})
	if err != nil {
		return usage.Budget{}, fmt.Errorf("reading the monthly budget: %w", err)
	}
	return b, nil
}

// Record adds one paid call.
func (r *UsageRepository) Record(ctx context.Context, costMicroUSD int64, at time.Time) error {
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx, `INSERT INTO llm_calls (owner_id, created_at, cost_micro_usd) VALUES ($1, $2, $3)`, ownerID, at.UTC(), costMicroUSD)
		return err
	})
	if err != nil {
		return fmt.Errorf("recording a call to the LLM: %w", err)
	}
	return nil
}

// monthlyTotalsSQL groups everything one Owner ($1) spent by UTC month, most
// recent first. A generation saved before usage was recorded has NULL tokens and
// cost: it counts as a generation whose cost is unknown.
const monthlyTotalsSQL = `
WITH entries AS (
    SELECT created_at, 'generation' AS kind, input_tokens, output_tokens, cost_micro_usd FROM tailored_resumes WHERE owner_id = $1
    UNION ALL
    SELECT created_at, 'import', input_tokens, output_tokens, cost_micro_usd FROM import_usages WHERE owner_id = $1
    UNION ALL
    SELECT created_at, 'letter', input_tokens, output_tokens, cost_micro_usd FROM cover_letters WHERE owner_id = $1
    UNION ALL
    SELECT created_at, 'chat', input_tokens, output_tokens, cost_micro_usd FROM chat_usages WHERE owner_id = $1
    UNION ALL
    SELECT created_at, 'questions', input_tokens, output_tokens, cost_micro_usd FROM question_usages WHERE owner_id = $1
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
	var totals []usage.MonthlyTotal
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx, monthlyTotalsSQL, ownerID)
		if err != nil {
			return err
		}
		totals, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (m usage.MonthlyTotal, err error) {
			err = row.Scan(&m.Month, &m.Generations, &m.Imports, &m.CoverLetters, &m.ChatAnswers, &m.QuestionRounds, &m.InputTokens, &m.OutputTokens, &m.CostMicroUSD, &m.UnknownCost)
			return m, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading monthly usage: %w", err)
	}
	return totals, nil
}
