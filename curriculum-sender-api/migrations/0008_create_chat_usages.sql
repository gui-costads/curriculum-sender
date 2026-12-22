-- What each chat answer cost at the LLM. The chat is not saved (it lives in
-- the Owner's page), but each answer was paid for: these rows count in the
-- monthly total. Same shape as import_usages (migration 0006).
CREATE TABLE chat_usages (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    created_at     timestamptz NOT NULL,
    usage_model    text        NOT NULL,
    input_tokens   bigint      NOT NULL CHECK (input_tokens >= 0),
    output_tokens  bigint      NOT NULL CHECK (output_tokens >= 0),
    cost_micro_usd bigint      CHECK (cost_micro_usd >= 0)
);
