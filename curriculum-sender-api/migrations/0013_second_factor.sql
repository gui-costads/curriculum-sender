-- The second factor and getting back in (ADR 0003). None of these tables has
-- row-level security: they are used before anyone is identified.

-- secret is encrypted with a key that is only in the environment
-- (SECOND_FACTOR_KEY). last_step remembers the last code used: it does not
-- work twice.
CREATE TABLE second_factors (
    owner_id   uuid        PRIMARY KEY REFERENCES accounts (owner_id),
    secret     bytea       NOT NULL,
    last_step  bigint      NOT NULL,
    created_at timestamptz NOT NULL
);

-- SHA-256 of each recovery code; using one deletes it.
CREATE TABLE recovery_codes (
    owner_id  uuid  NOT NULL REFERENCES second_factors (owner_id) ON DELETE CASCADE,
    code_hash bytea NOT NULL,
    PRIMARY KEY (owner_id, code_hash)
);

-- A sign-in with the right password and still no code. It is not a session,
-- and lasts 10 minutes. setup_secret (encrypted) is the second factor being
-- offered to who has none.
CREATE TABLE sign_in_challenges (
    token_hash   bytea       PRIMARY KEY,
    owner_id     uuid        NOT NULL REFERENCES accounts (owner_id),
    setup_secret bytea,
    created_at   timestamptz NOT NULL
);
CREATE INDEX sign_in_challenges_owner_idx ON sign_in_challenges (owner_id);

-- Pending links to choose a new password; using one deletes it.
CREATE TABLE recovery_links (
    token_hash          bytea       PRIMARY KEY,
    owner_id            uuid        NOT NULL UNIQUE REFERENCES accounts (owner_id),
    reset_second_factor boolean     NOT NULL,
    created_at          timestamptz NOT NULL,
    expires_at          timestamptz NOT NULL
);

ALTER TABLE security_events DROP CONSTRAINT security_events_kind_check;
ALTER TABLE security_events ADD CONSTRAINT security_events_kind_check CHECK (kind IN
    ('sign_in_failed', 'password_accepted', 'code_failed', 'signed_in', 'signed_out', 'password_reset'));

-- The IPv6 /48 of the address, or the address itself. Empty in old rows: they
-- count for an hour at most.
ALTER TABLE security_events ADD COLUMN network text NOT NULL DEFAULT '';
CREATE INDEX security_events_network_idx ON security_events (network, at);
CREATE INDEX security_events_owner_idx ON security_events (owner_id, at);

-- Sessions from before were opened with the password alone. Everyone signs in
-- again and sets up the second factor.
DELETE FROM sessions;
