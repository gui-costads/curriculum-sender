package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/usage"
)

// TailoredResumeRepository implements tailoring.Repository on the
// tailored_resumes table. Rows are only inserted, never updated (immutable).
type TailoredResumeRepository struct {
	db *pgxpool.Pool
}

func NewTailoredResumeRepository(db *pgxpool.Pool) *TailoredResumeRepository {
	return &TailoredResumeRepository{db: db}
}

func (r *TailoredResumeRepository) Save(ctx context.Context, t tailoring.TailoredResume) error {
	content, err := resumejson.MarshalTailored(t.Content())
	if err != nil {
		return fmt.Errorf("encoding tailored resume %s: %w", t.ID(), err)
	}
	// nil pointers become NULL: no usage recorded, or an unknown cost.
	var (
		model         *string
		input, output *int64
		costMicroUSD  *int64
	)
	if u, ok := t.Usage(); ok {
		model, input, output = &u.Model, &u.InputTokens, &u.OutputTokens
		if u.CostKnown {
			costMicroUSD = &u.CostMicroUSD
		}
	}
	_, err = r.db.Exec(ctx,
		`INSERT INTO tailored_resumes (id, job_posting_id, resume_version, job_description, content, created_at,
		                               usage_model, input_tokens, output_tokens, cost_micro_usd)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		string(t.ID()), string(t.PostingID()), t.ResumeVersion(), t.JobDescription().String(), content, t.CreatedAt(),
		model, input, output, costMicroUSD,
	)
	if err != nil {
		return fmt.Errorf("saving tailored resume %s: %w", t.ID(), err)
	}
	return nil
}

func (r *TailoredResumeRepository) ListByPosting(ctx context.Context, postingID job.ID) ([]tailoring.TailoredResume, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id::text, job_posting_id::text, resume_version, job_description, content, created_at,
		        usage_model, input_tokens, output_tokens, cost_micro_usd
		   FROM tailored_resumes WHERE job_posting_id = $1
		  ORDER BY created_at DESC, id`,
		string(postingID),
	)
	if err != nil {
		return nil, fmt.Errorf("listing tailored resumes: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (tailoring.TailoredResume, error) {
		var (
			id, posting, description string
			version                  int
			content                  []byte // jsonb arrives as raw JSON bytes
			createdAt                time.Time
			model                    *string // NULL arrives as nil
			input, output, cost      *int64
		)
		if err := row.Scan(&id, &posting, &version, &description, &content, &createdAt,
			&model, &input, &output, &cost); err != nil {
			return tailoring.TailoredResume{}, err
		}
		c, err := resumejson.UnmarshalTailored(content)
		if err != nil {
			return tailoring.TailoredResume{}, fmt.Errorf("decoding tailored resume %s: %w", id, err)
		}
		tr, err := tailoring.RestoreTailoredResume(id, posting, version, description, c, createdAt.UTC())
		if err != nil || model == nil || input == nil || output == nil {
			return tr, err
		}
		u := usage.Usage{Model: *model, InputTokens: *input, OutputTokens: *output}
		if cost != nil {
			u.CostMicroUSD, u.CostKnown = *cost, true
		}
		return tr.WithUsage(u), nil
	})
	if err != nil {
		return nil, fmt.Errorf("listing tailored resumes: %w", err)
	}
	return list, nil
}

// Compile-time check that the type satisfies the port.
var _ tailoring.Repository = (*TailoredResumeRepository)(nil)
