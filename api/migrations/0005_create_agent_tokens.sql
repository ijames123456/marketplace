-- 0005_create_agent_tokens
--
-- Same rules as 0001: forward-only, no BEGIN/COMMIT here.

CREATE TABLE agent_tokens (
    id         TEXT        PRIMARY KEY, -- "at_" + random; names the token for revoke and logs
    token_hash BYTEA       NOT NULL,    -- SHA-256 of the token, never the token
    user_id    TEXT        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT        NOT NULL,
    scopes     TEXT[]      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT agent_tokens_id_not_empty      CHECK (id <> ''),
    CONSTRAINT agent_tokens_token_hash_unique UNIQUE (token_hash),
    CONSTRAINT agent_tokens_token_hash_sha256 CHECK (octet_length(token_hash) = 32),
    -- Only "at least one". There is deliberately no CHECK on the scope names:
    -- the closed list lives in Go (auth.Scope), and a database copy would need
    -- a new migration for every new scope.
    CONSTRAINT agent_tokens_scopes_not_empty  CHECK (cardinality(scopes) > 0)
);

-- Used by ON DELETE CASCADE, and by "delete where id AND user_id".
CREATE INDEX agent_tokens_user_id_idx ON agent_tokens (user_id);
