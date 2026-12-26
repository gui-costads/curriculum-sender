-- Who is signed in, and the security log (ADR 0003). No row-level security:
-- both are used before anyone is identified. Sessions keep only the SHA-256
-- of the token in the cookie.
CREATE TABLE sessions (
    token_hash   bytea       PRIMARY KEY,
    owner_id     uuid        NOT NULL REFERENCES accounts (owner_id),
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz NOT NULL
);
CREATE INDEX sessions_owner_idx ON sessions (owner_id);

-- subject is the SHA-256 of the e-mail typed, never its text: it could be a
-- password in the wrong field. Rows older than 90 days are erased. The waits
-- after wrong passwords are counted here, so there is no second record of
-- them to disagree with.
CREATE TABLE security_events (
    id       bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at       timestamptz NOT NULL,
    kind     text        NOT NULL CHECK (kind IN ('sign_in_failed', 'signed_in', 'signed_out')),
    address  text        NOT NULL,
    subject  bytea,
    owner_id uuid        REFERENCES owners (id)
);
CREATE INDEX security_events_address_idx ON security_events (address, at);
CREATE INDEX security_events_at_idx ON security_events (at);
