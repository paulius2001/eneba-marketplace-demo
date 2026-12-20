CREATE TABLE home_blocks (
    code text PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('banner', 'featured', 'best_sellers')),
    position integer NOT NULL,
    heading text NOT NULL,
    body text,
    image_url text,
    destination text,
    starts_at timestamptz,
    ends_at timestamptz,
    CHECK (starts_at < ends_at)
);

CREATE TABLE home_block_products (
    block_code text NOT NULL REFERENCES home_blocks(code),
    product_id bigint NOT NULL REFERENCES products(id),
    position integer NOT NULL,
    PRIMARY KEY (block_code, product_id),
    UNIQUE (block_code, position)
);
