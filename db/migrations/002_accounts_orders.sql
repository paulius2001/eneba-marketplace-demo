CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email = lower(trim(email)) AND email <> ''),
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

-- Only successful simulated payments create orders.
CREATE TABLE orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id),
    checkout_id uuid NOT NULL,
    total_cents integer NOT NULL CHECK (total_cents > 0),
    purchased_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, checkout_id)
);

CREATE TABLE order_items (
    order_id bigint NOT NULL REFERENCES orders(id),
    offer_id bigint NOT NULL REFERENCES offers(id),
    product_title text NOT NULL,
    platform text NOT NULL,
    region text NOT NULL,
    seller_name text NOT NULL,
    price_cents integer NOT NULL CHECK (price_cents > 0),
    demo_key text NOT NULL UNIQUE CHECK (demo_key LIKE 'DEMO-_%'),
    PRIMARY KEY (order_id, offer_id)
);
