-- 0002_create_users_and_sessions
--
-- Same rules as 0001: forward-only, no BEGIN/COMMIT here.

CREATE TABLE users (
    id            TEXT        PRIMARY KEY,
    -- Stored trimmed and lower-cased by auth.Service. There is deliberately no
    -- CHECK (email = lower(email)): PostgreSQL's lower() depends on the locale
    -- and can disagree with Go for non-ASCII letters.
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT users_id_not_empty      CHECK (id <> ''),
    CONSTRAINT users_email_not_empty   CHECK (email <> ''),
    -- The database, not Go, decides who gets an email when two ask at once.
    CONSTRAINT users_email_unique      UNIQUE (email),
    -- A safety net against ever storing a plain password.
    CONSTRAINT users_password_argon2id CHECK (password_hash LIKE '$argon2id$%')
);

CREATE TABLE sessions (
    token_hash BYTEA       PRIMARY KEY, -- SHA-256 of the token, never the token
    user_id    TEXT        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT sessions_token_hash_sha256 CHECK (octet_length(token_hash) = 32)
);

-- Used by ON DELETE CASCADE, and later by "log out everywhere".
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
