-- 0003_create_cart_items
--
-- Same rules as 0001: forward-only, no BEGIN/COMMIT here.
-- There is no "carts" table: every user has exactly one cart, made of its lines.

CREATE TABLE cart_items (
    user_id    TEXT    NOT NULL,
    product_id TEXT    NOT NULL,
    quantity   INTEGER NOT NULL,
    -- The order lines were added. ON CONFLICT DO UPDATE keeps it. A timestamp
    -- could tie; an identity value cannot.
    line_no    BIGINT  GENERATED ALWAYS AS IDENTITY,

    -- One line per product per user. Its index also serves "the cart of a user".
    CONSTRAINT cart_items_pkey PRIMARY KEY (user_id, product_id),
    -- Named so that Go can tell which of the two was violated.
    CONSTRAINT cart_items_user_fkey    FOREIGN KEY (user_id)    REFERENCES users (id)    ON DELETE CASCADE,
    CONSTRAINT cart_items_product_fkey FOREIGN KEY (product_id) REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT cart_items_quantity_range CHECK (quantity BETWEEN 1 AND 99)
);

-- Used by ON DELETE CASCADE from products.
CREATE INDEX cart_items_product_id_idx ON cart_items (product_id);
