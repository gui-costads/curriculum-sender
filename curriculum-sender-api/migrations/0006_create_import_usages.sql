-- What each resume import cost at the LLM. The import saves no resume, but
-- it was paid for: these rows count in the monthly total next to the
-- tailored resumes' usage. cost_micro_usd is NULL when the model's price
-- was unknown (millionths of a dollar).
CREATE TABLE import_usages (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at     timestamptz NOT NULL,
    usage_model    text        NOT NULL,
    input_tokens   bigint      NOT NULL CHECK (input_tokens >= 0),
    output_tokens  bigint      NOT NULL CHECK (output_tokens >= 0),
    cost_micro_usd bigint      CHECK (cost_micro_usd >= 0)
);
