-- How an Owner gets in (ADRs 0002 and 0003). Neither table has row-level
-- security: both are read before anyone is identified. No secret is stored
-- readable: only the Argon2id hash of the password and the SHA-256 of the
-- invitation's token.
CREATE TABLE accounts (
    owner_id      uuid        PRIMARY KEY REFERENCES owners (id),
    email         text        NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text        NOT NULL,
    created_at    timestamptz NOT NULL,
    disabled_at   timestamptz
);

-- Pending invitations only: accepting one deletes it. owner_id is set when
-- the invitation hands over data that already exists.
CREATE TABLE invitations (
    token_hash bytea       PRIMARY KEY,
    email      text        NOT NULL UNIQUE CHECK (email = lower(email)),
    owner_id   uuid        UNIQUE REFERENCES owners (id),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);
