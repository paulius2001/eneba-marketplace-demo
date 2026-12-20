CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE,
    title text NOT NULL,
    platform text NOT NULL,
    region text NOT NULL,
    description text NOT NULL,
    cover_url text,
    UNIQUE (title, platform, region)
);

CREATE TABLE sellers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE
);

CREATE TABLE offers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id),
    seller_id bigint NOT NULL REFERENCES sellers(id),
    price_cents integer NOT NULL CHECK (price_cents > 0),
    active boolean NOT NULL DEFAULT true,
    UNIQUE (product_id, seller_id)
);

CREATE VIEW catalog AS
SELECT p.*, min(o.price_cents) AS from_price_cents
FROM products p
JOIN offers o ON o.product_id = p.id AND o.active
GROUP BY p.id;
