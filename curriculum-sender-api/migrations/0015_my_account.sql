-- "My account" (ADR 0003): what people change in their own account.

ALTER TABLE security_events DROP CONSTRAINT security_events_kind_check;
ALTER TABLE security_events ADD CONSTRAINT security_events_kind_check CHECK (kind IN
    ('sign_in_failed', 'password_accepted', 'code_failed', 'signed_in', 'signed_out', 'password_reset',
     'password_confirmed', 'code_accepted', 'password_changed', 'second_factor_changed', 'recovery_codes_changed', 'sessions_ended'));

-- Where the session was opened, for its owner to recognise it. Empty in the
-- ones opened before.
ALTER TABLE sessions ADD COLUMN address text NOT NULL DEFAULT '';

-- The new second factor someone signed in is putting in another app. The
-- current one works until this one is activated, within 10 minutes. It
-- belongs to one session and ends with it.
CREATE TABLE second_factor_offers (
    session_hash bytea       PRIMARY KEY REFERENCES sessions (token_hash) ON DELETE CASCADE,
    secret       bytea       NOT NULL, -- encrypted, as in second_factors
    created_at   timestamptz NOT NULL
);
