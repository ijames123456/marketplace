-- 0001_create_products
--
-- Rules for migrations in this project:
--   * Forward-only. Never edit a migration that has been applied anywhere
--     (a laptop other than yours counts). Fix mistakes with a NEW migration.
--   * One migration = one transaction (scripts/migrate.sh does this).
--     PostgreSQL supports transactional DDL: a failure halfway leaves nothing behind.
--   * No BEGIN/COMMIT in this file; the runner adds them.

-- pg_trgm provides the trigram index that makes "contains" searches fast.
-- It is a "trusted" extension, so the database OWNER may create it
-- (no superuser needed) on PostgreSQL 13 and later.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE products (
    id           TEXT        PRIMARY KEY,
    name         TEXT        NOT NULL,
    description  TEXT        NOT NULL DEFAULT '',
    price_satang BIGINT      NOT NULL,
    stock        INTEGER     NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- The same rules as catalog.Product.Validate(). Service checks them first
    -- (good error messages); these are the safety net if a bug or a future
    -- code path (a script, an import, another service) skips the Service.
    -- Hitting one of these in production means a bug: it surfaces as HTTP 500.
    CONSTRAINT products_id_not_empty     CHECK (id <> ''),
    CONSTRAINT products_name_not_blank   CHECK (btrim(name) <> ''),
    CONSTRAINT products_price_positive   CHECK (price_satang > 0),
    CONSTRAINT products_stock_not_negative CHECK (stock >= 0)
);

-- GIN trigram indexes let  name ILIKE '%text%'  avoid scanning every row.
-- A plain B-tree index cannot help a pattern that starts with '%'.
CREATE INDEX products_name_trgm_idx        ON products USING gin (name        gin_trgm_ops);
CREATE INDEX products_description_trgm_idx ON products USING gin (description gin_trgm_ops);
