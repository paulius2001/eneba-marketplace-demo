-- Run through setup.sql, inside its transaction.
CREATE TEMP TABLE demo_products (
    slug text PRIMARY KEY, title text, platform text, region text,
    description text, base_cents integer
) ON COMMIT DROP;
INSERT INTO demo_products VALUES
    ('ashfall-atlas', 'Ashfall Atlas', 'PC', 'Europe', 'Map a volcanic frontier before the next eruption.', 499),
    ('neon-narrows', 'Neon Narrows', 'Console', 'Global', 'Race electric boats through midnight canals.', 1199),
    ('orbit-orchard', 'Orbit Orchard', 'Handheld', 'Global', 'Grow a fruit farm on a rotating space station.', 1899),
    ('frostline-express', 'Frostline Express', 'PC', 'Global', 'Dispatch trains across a frozen mountain pass.', 2599),
    ('the-last-lantern', 'The Last Lantern', 'Console', 'Europe', 'Guide lost spirits through a moonlit marsh.', 3299),
    ('copper-reef', 'Copper Reef', 'Handheld', 'Global', 'Salvage machines from a flooded city.', 499),
    ('skybound-bakery', 'Skybound Bakery', 'PC', 'Global', 'Deliver fresh bread to floating villages.', 1199),
    ('static-valley', 'Static Valley', 'Console', 'Global', 'Decode signals from an abandoned radio tower.', 1899),
    ('mosswood-pact', 'Mosswood Pact', 'Handheld', 'Europe', 'Lead woodland clans in turn-based battles.', 2599),
    ('glass-horizon', 'Glass Horizon', 'PC', 'Global', 'Sail a solar skiff across a crystal desert.', 3299),
    ('snowcap-circuit', 'Snowcap Circuit', 'Console', 'Global', 'Drift through alpine rally stages.', 499),
    ('clockwork-harbor', 'Clockwork Harbor', 'Handheld', 'Global', 'Build a shipping network with mechanical cranes.', 1199),
    ('echoes-of-ember', 'Echoes of Ember', 'PC', 'Europe', 'Rebuild a forge with fire spirits.', 1899),
    ('quiet-comet', 'Quiet Comet', 'Console', 'Global', 'Photograph rare planets on a silent voyage.', 2599),
    ('riverstone-keep', 'Riverstone Keep', 'Handheld', 'Global', 'Defend a riverside fortress against the tide.', 3299),
    ('pixel-pilots', 'Pixel Pilots', 'PC', 'Global', 'Dodge asteroids in a retro arcade racer.', 499),
    ('midnight-museum', 'Midnight Museum', 'Console', 'Europe', 'Solve a mystery among moving paintings.', 1199),
    ('paper-kingdoms', 'Paper Kingdoms', 'Handheld', 'Global', 'Fold landscapes to connect tiny kingdoms.', 1899),
    ('tundra-tactics', 'Tundra Tactics', 'PC', 'Global', 'Command a rescue squad on shifting ice.', 2599),
    ('golden-switchback', 'Golden Switchback', 'Console', 'Global', 'Cycle through a chain of mountain villages.', 3299),
    ('cloud-cartographer', 'Cloud Cartographer', 'Handheld', 'Europe', 'Chart storm fronts aboard a research balloon.', 499),
    ('velvet-frequency', 'Velvet Frequency', 'PC', 'Global', 'Mix tracks for a late-night radio show.', 1199),
    ('sunken-signals', 'Sunken Signals', 'Console', 'Global', 'Trace a distress beacon below the waves.', 1899),
    ('winter-workshop', 'Winter Workshop', 'Handheld', 'Global', 'Build a toy factory with clever conveyor belts.', 2599),
    ('wildflower-station', 'Wildflower Station', 'PC', 'Europe', 'Restore a botanical garden beside a railway.', 3299),
    ('cobalt-courier', 'Cobalt Courier', 'Console', 'Global', 'Run rooftop deliveries against the clock.', 499),
    ('starling-squadron', 'Starling Squadron', 'Handheld', 'Global', 'Fly formation missions through asteroid belts.', 1199),
    ('dune-drifters', 'Dune Drifters', 'PC', 'Global', 'Tune a sand buggy for desert endurance races.', 1899),
    ('marble-monastery', 'Marble Monastery', 'Console', 'Europe', 'Solve rolling puzzles in a hillside sanctuary.', 2599),
    ('aurora-archive', 'Aurora Archive', 'Handheld', 'Global', 'Recover memories stored in northern lights.', 3299);

INSERT INTO products (slug, title, platform, region, description)
SELECT slug, title, platform, region, description FROM demo_products
ON CONFLICT (slug) DO NOTHING;

CREATE TEMP TABLE demo_sellers (name text PRIMARY KEY, slot integer) ON COMMIT DROP;
INSERT INTO demo_sellers VALUES
    ('Demo · Quillbyte Otter', 0),
    ('Demo · Plumgear Finch', 1),
    ('Demo · Moonpixel Yak', 2),
    ('Demo · Mintcloud Moth', 3);

INSERT INTO sellers (name) SELECT name FROM demo_sellers
ON CONFLICT (name) DO NOTHING;

-- Stable seller ranks independent of generated IDs.
CREATE TEMP VIEW demo_prices AS
WITH ranked AS (
    SELECT p.id AS product_id, s.id AS seller_id, d.base_cents,
           (ds.slot + d.base_cents / 100) % 4 AS tier,
           ascii(left(d.slug, 1)) + length(d.slug) + ds.slot AS variation
    FROM demo_products d JOIN products p USING (slug)
    CROSS JOIN demo_sellers ds JOIN sellers s ON s.name = ds.name
)
SELECT product_id, seller_id, base_cents + 75 * tier AS old_price,
       base_cents + CASE tier
           WHEN 0 THEN 0
           WHEN 1 THEN 25 + 25 * (variation % 3)
           WHEN 2 THEN 125 + 25 * (variation % 5)
           ELSE 350 + 50 * (variation % 8)
       END AS new_price
FROM ranked;

INSERT INTO offers (product_id, seller_id, price_cents)
SELECT product_id, seller_id, new_price FROM demo_prices
ON CONFLICT (product_id, seller_id) DO NOTHING;

INSERT INTO home_blocks (code, kind, position, heading, body, destination, starts_at, ends_at)
VALUES
    ('winter', 'banner', 1, 'Winter picks', 'Discover snowy adventures for the holidays.', '/store', '2026-12-01 00:00+02', '2027-01-01 00:00+02'),
    ('regular', 'banner', 1, 'Find your next game', 'Compare offers from four demo sellers.', '/store', '2027-01-01 00:00+02', NULL),
    ('picks', 'featured', 2, 'Featured games', NULL, '/store', NULL, NULL),
    ('popular', 'best_sellers', 3, 'Best sellers', NULL, '/store', NULL, NULL)
ON CONFLICT (code) DO NOTHING;

INSERT INTO home_block_products (block_code, product_id, position)
SELECT 'picks', p.id, selection.position
FROM (VALUES ('frostline-express', 1), ('neon-narrows', 2),
             ('orbit-orchard', 3), ('aurora-archive', 4)) AS selection(slug, position)
JOIN products p USING (slug)
ON CONFLICT DO NOTHING;
