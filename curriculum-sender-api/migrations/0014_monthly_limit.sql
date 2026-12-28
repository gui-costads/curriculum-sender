-- The monthly limit of each Owner (ADR 0002).

-- One row per paid call to the LLM, useful or not. The *_usages tables and
-- the tailored resumes only have the answers that were used, so a limit
-- counted from them would miss every refused one.
CREATE TABLE llm_calls (
    id             bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id       uuid        NOT NULL REFERENCES owners (id),
    created_at     timestamptz NOT NULL,
    cost_micro_usd bigint      NOT NULL CHECK (cost_micro_usd >= 0)
);
CREATE INDEX llm_calls_owner_month ON llm_calls (owner_id, created_at);

ALTER TABLE llm_calls ENABLE ROW LEVEL SECURITY;
ALTER TABLE llm_calls FORCE ROW LEVEL SECURITY;
CREATE POLICY owner_isolation ON llm_calls
    USING (owner_id = nullif(current_setting('app.owner_id', true), '')::uuid);

-- NULL: the default of the application (usage.DefaultMonthlyLimit).
ALTER TABLE accounts ADD COLUMN monthly_limit_micro_usd bigint CHECK (monthly_limit_micro_usd >= 0);
