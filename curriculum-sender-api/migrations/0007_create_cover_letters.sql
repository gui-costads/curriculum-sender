-- CoverLetters: written on demand from a TailoredResume, immutable once
-- inserted (a new letter for the same tailored resume is a new row; the
-- latest is the current one). content is
-- {"paragraphs": [{"text": "...", "sources": [{"experience": 0, "highlight": 1}]}]}.
-- Usage columns as in tailored_resumes (migration 0005).
CREATE TABLE cover_letters (
    id                 uuid        PRIMARY KEY,
    tailored_resume_id uuid        NOT NULL REFERENCES tailored_resumes (id),
    content            jsonb       NOT NULL,
    created_at         timestamptz NOT NULL,
    usage_model        text,
    input_tokens       bigint CHECK (input_tokens >= 0),
    output_tokens      bigint CHECK (output_tokens >= 0),
    cost_micro_usd     bigint CHECK (cost_micro_usd >= 0),
    CONSTRAINT cover_letters_usage_complete CHECK (
        (usage_model IS NULL) = (input_tokens IS NULL)
        AND (usage_model IS NULL) = (output_tokens IS NULL)
        AND (cost_micro_usd IS NULL OR usage_model IS NOT NULL)
    )
);

CREATE INDEX cover_letters_by_tailored ON cover_letters (tailored_resume_id, created_at DESC);
