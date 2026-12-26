package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/job"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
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
	guidance, err := encodeGuidance(t.Guidance())
	if err != nil {
		return fmt.Errorf("encoding the guidance of %s: %w", t.ID(), err)
	}
	model, input, output, costMicroUSD := usageColumns(t.Usage())
	err = asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO tailored_resumes (owner_id, id, job_posting_id, resume_version, job_description, content, created_at,
			                               usage_model, input_tokens, output_tokens, cost_micro_usd, guidance)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			ownerID, string(t.ID()), string(t.PostingID()), t.ResumeVersion(), t.JobDescription().String(), content, t.CreatedAt(),
			model, input, output, costMicroUSD, guidance,
		)
		return err
	})
	if err != nil {
		return fmt.Errorf("saving tailored resume %s: %w", t.ID(), err)
	}
	return nil
}

func (r *TailoredResumeRepository) ListByPosting(ctx context.Context, postingID job.ID) ([]tailoring.TailoredResume, error) {
	var list []tailoring.TailoredResume
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx,
			`SELECT id::text, job_posting_id::text, resume_version, job_description, content, created_at,
		        usage_model, input_tokens, output_tokens, cost_micro_usd, guidance
		   FROM tailored_resumes WHERE owner_id = $1 AND job_posting_id = $2
		  ORDER BY created_at DESC, id`,
			ownerID, string(postingID),
		)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, scanTailored)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("listing tailored resumes: %w", err)
	}
	return list, nil
}

// scanTailored reads one row of ListByPosting.
func scanTailored(row pgx.CollectableRow) (tailoring.TailoredResume, error) {
	var (
		id, posting, description string
		version                  int
		content, guidance        []byte // jsonb arrives as raw JSON bytes
		createdAt                time.Time
		model                    *string // NULL arrives as nil
		input, output, cost      *int64
	)
	if err := row.Scan(&id, &posting, &version, &description, &content, &createdAt,
		&model, &input, &output, &cost, &guidance); err != nil {
		return tailoring.TailoredResume{}, err
	}
	c, err := resumejson.UnmarshalTailored(content)
	if err != nil {
		return tailoring.TailoredResume{}, fmt.Errorf("decoding tailored resume %s: %w", id, err)
	}
	g, err := decodeGuidance(guidance)
	if err != nil {
		return tailoring.TailoredResume{}, fmt.Errorf("decoding the guidance of %s: %w", id, err)
	}
	tr, err := tailoring.RestoreTailoredResume(id, posting, version, description, c, createdAt.UTC())
	if err != nil {
		return tr, err
	}
	return tr.WithGuidance(g).WithUsage(usageFromColumns(model, input, output, cost)), nil
}

// guidanceRow is how one answer is stored: the domain type has no json tags.
type guidanceRow struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

func encodeGuidance(gs []tailoring.Guidance) ([]byte, error) {
	rows := make([]guidanceRow, len(gs)) // [] and never null
	for i, g := range gs {
		rows[i] = guidanceRow(g)
	}
	return json.Marshal(rows)
}

func decodeGuidance(data []byte) ([]tailoring.Guidance, error) {
	var rows []guidanceRow
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	var gs []tailoring.Guidance
	for _, r := range rows {
		gs = append(gs, tailoring.Guidance(r))
	}
	return gs, nil
}

// Compile-time check that the type satisfies the port.
var _ tailoring.Repository = (*TailoredResumeRepository)(nil)
