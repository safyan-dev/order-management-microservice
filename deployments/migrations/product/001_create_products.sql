CREATE TABLE products (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    price_cents BIGINT NOT NULL CHECK (price_cents >= 0),
    stock_qty   INTEGER NOT NULL CHECK (stock_qty >= 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
