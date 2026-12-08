-- 0004_create_idempotency_keys
--
-- Same rules as 0001: forward-only, no BEGIN/COMMIT here.

CREATE TABLE idempotency_keys (
    user_id      TEXT        NOT NULL,
    key          TEXT        NOT NULL,
    fingerprint  BYTEA       NOT NULL,
    -- A copy of the product as it was created. A replay must give the same
    -- answer after the product has changed or gone, so there is no foreign key
    -- to products.
    product_id   TEXT        NOT NULL,
    name         TEXT        NOT NULL,
    description  TEXT        NOT NULL,
    price_satang BIGINT      NOT NULL,
    stock        INTEGER     NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,

    -- The scope is user + key. This index is also what makes a second request
    -- with the same key wait for the first one.
    CONSTRAINT idempotency_keys_pkey PRIMARY KEY (user_id, key),
    CONSTRAINT idempotency_keys_user_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT idempotency_keys_key_length CHECK (char_length(key) BETWEEN 1 AND 255),
    CONSTRAINT idempotency_keys_fingerprint_length CHECK (octet_length(fingerprint) = 32)
);
