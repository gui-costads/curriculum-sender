-- The questions Claude asks before tailoring, when the Owner wants them.
-- The answers are part of what generated a tailored resume, so they are kept
-- with it: [{"question", "answer"}], empty when nothing was asked.
ALTER TABLE tailored_resumes ADD COLUMN guidance jsonb NOT NULL DEFAULT '[]';

-- What each round of questions cost. Same shape as chat_usages (0008).
CREATE TABLE question_usages (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at     timestamptz NOT NULL,
    usage_model    text        NOT NULL,
    input_tokens   bigint      NOT NULL CHECK (input_tokens >= 0),
    output_tokens  bigint      NOT NULL CHECK (output_tokens >= 0),
    cost_micro_usd bigint      CHECK (cost_micro_usd >= 0)
);
