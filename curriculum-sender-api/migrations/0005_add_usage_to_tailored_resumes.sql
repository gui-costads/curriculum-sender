-- What generating each tailored resume consumed at the LLM. NULL in all
-- four for rows saved before usage was recorded; cost_micro_usd alone is
-- NULL when the model's price was unknown (millionths of a dollar).
ALTER TABLE tailored_resumes
    ADD COLUMN usage_model    text,
    ADD COLUMN input_tokens   bigint CHECK (input_tokens >= 0),
    ADD COLUMN output_tokens  bigint CHECK (output_tokens >= 0),
    ADD COLUMN cost_micro_usd bigint CHECK (cost_micro_usd >= 0),
    ADD CONSTRAINT tailored_resumes_usage_complete CHECK (
        (usage_model IS NULL) = (input_tokens IS NULL)
        AND (usage_model IS NULL) = (output_tokens IS NULL)
        AND (cost_micro_usd IS NULL OR usage_model IS NOT NULL)
    );
