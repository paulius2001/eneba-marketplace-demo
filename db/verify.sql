\set ON_ERROR_STOP on
SELECT current_database(), version();
SELECT extversion FROM pg_extension WHERE extname = 'pg_trgm';
SELECT version FROM schema_migrations ORDER BY version;
SELECT (SELECT count(*) FROM products) AS products,
       (SELECT count(*) FROM sellers) AS sellers,
       (SELECT count(*) FROM offers) AS offers,
       (SELECT count(*) FROM catalog) AS listings;
-- Expect zero rows on a fresh demo database.
SELECT p.slug FROM products p
LEFT JOIN offers o ON o.product_id = p.id AND o.active
LEFT JOIN catalog c ON c.id = p.id
GROUP BY p.slug, c.from_price_cents
HAVING count(DISTINCT o.seller_id) <> 4
    OR min(o.price_cents) IS DISTINCT FROM c.from_price_cents;
SELECT day, heading FROM home_blocks
CROSS JOIN (VALUES ('2026-12-15 12:00+02'::timestamptz),
                   ('2027-01-01 00:00+02'::timestamptz)) dates(day)
WHERE kind = 'banner' AND (starts_at IS NULL OR starts_at <= day)
AND (ends_at IS NULL OR day < ends_at)
ORDER BY day;

-- The unedited seed has four different lowest-price sellers across the catalog.
SELECT s.name, count(*) AS cheapest_listings
FROM catalog c JOIN offers o ON o.product_id=c.id AND o.active
  AND o.price_cents=c.from_price_cents
JOIN sellers s ON s.id=o.seller_id
GROUP BY s.name ORDER BY s.name;

SELECT p.title, array_agg(o.price_cents ORDER BY o.price_cents) AS active_cents,
       round(avg(o.price_cents),2) AS mean_cents,
       percentile_cont(0.5) WITHIN GROUP (ORDER BY o.price_cents) AS median_cents
FROM products p JOIN offers o ON o.product_id=p.id AND o.active
WHERE p.slug IN ('neon-narrows','orbit-orchard')
GROUP BY p.title ORDER BY p.title;
