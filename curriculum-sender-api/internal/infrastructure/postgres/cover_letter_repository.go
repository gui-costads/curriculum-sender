package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/resume/resumejson"
	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

// CoverLetterRepository stores CoverLetters in cover_letters.
type CoverLetterRepository struct {
	db *pgxpool.Pool
}

func NewCoverLetterRepository(db *pgxpool.Pool) *CoverLetterRepository {
	return &CoverLetterRepository{db: db}
}

// letterContent is the jsonb format of a letter (storage only; the API has
// its own response type).
type letterContent struct {
	Paragraphs []letterParagraph `json:"paragraphs"`
}

type letterParagraph struct {
	Text    string                  `json:"text"`
	Sources []resumejson.SourceJSON `json:"sources"`
}

func (r *CoverLetterRepository) Save(ctx context.Context, c tailoring.CoverLetter) error {
	var content letterContent
	for _, p := range c.Paragraphs() {
		sources := make([]resumejson.SourceJSON, len(p.Sources))
		for i, s := range p.Sources {
			sources[i] = resumejson.NewSource(s)
		}
		content.Paragraphs = append(content.Paragraphs, letterParagraph{Text: p.Text, Sources: sources})
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return fmt.Errorf("encoding cover letter %s: %w", c.ID(), err)
	}
	model, input, output, cost := usageColumns(c.Usage())
	err = asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO cover_letters (owner_id, id, tailored_resume_id, content, created_at,
			                            usage_model, input_tokens, output_tokens, cost_micro_usd)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			ownerID, string(c.ID()), string(c.TailoredResumeID()), raw, c.CreatedAt(), model, input, output, cost)
		return err
	})
	if err != nil {
		return fmt.Errorf("saving cover letter %s: %w", c.ID(), err)
	}
	return nil
}

// LatestByTailoredResumes reads, in one query, the most recent letter of
// each of the given tailored resumes (DISTINCT ON keeps the first row of
// each group, in the ORDER BY order).
func (r *CoverLetterRepository) LatestByTailoredResumes(ctx context.Context, ids []tailoring.ID) (map[tailoring.ID]tailoring.CoverLetter, error) {
	out := map[tailoring.ID]tailoring.CoverLetter{}
	if len(ids) == 0 {
		return out, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = string(id)
	}
	var letters []tailoring.CoverLetter
	err := asOwner(ctx, r.db, func(tx pgx.Tx, ownerID string) error {
		rows, err := tx.Query(ctx,
			`SELECT DISTINCT ON (tailored_resume_id)
		        id::text, tailored_resume_id::text, content, created_at,
		        usage_model, input_tokens, output_tokens, cost_micro_usd
		   FROM cover_letters WHERE owner_id = $1 AND tailored_resume_id = ANY($2::uuid[])
		  ORDER BY tailored_resume_id, created_at DESC, id`,
			ownerID, keys)
		if err != nil {
			return err
		}
		letters, err = pgx.CollectRows(rows, scanLetter)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("reading cover letters: %w", err)
	}
	for _, c := range letters {
		out[c.TailoredResumeID()] = c
	}
	return out, nil
}

// scanLetter reads one row of LatestByTailoredResumes.
func scanLetter(row pgx.CollectableRow) (tailoring.CoverLetter, error) {
	var (
		id, tailoredID      string
		raw                 []byte
		createdAt           time.Time
		model               *string
		input, output, cost *int64
	)
	if err := row.Scan(&id, &tailoredID, &raw, &createdAt, &model, &input, &output, &cost); err != nil {
		return tailoring.CoverLetter{}, err
	}
	var content letterContent
	if err := json.Unmarshal(raw, &content); err != nil {
		return tailoring.CoverLetter{}, fmt.Errorf("decoding cover letter %s: %w", id, err)
	}
	paragraphs := make([]tailoring.Paragraph, len(content.Paragraphs))
	for i, p := range content.Paragraphs {
		sources := make([]tailoring.HighlightRef, len(p.Sources))
		for j, s := range p.Sources {
			sources[j] = s.Ref()
		}
		paragraphs[i] = tailoring.Paragraph{Text: p.Text, Sources: sources}
	}
	return tailoring.RestoreCoverLetter(id, tailoredID, paragraphs, createdAt.UTC(), usageFromColumns(model, input, output, cost))
}
