\set ON_ERROR_STOP on
BEGIN;
-- Hosted setup explicitly supplies the exact dedicated database name via psql -v.
\if :{?expected_db}
\else
  \set expected_db market_demo_2027
\endif
SELECT current_database() = :'expected_db'
       AND current_database() NOT IN ('postgres','template0','template1') AS dedicated \gset
\if :dedicated
\else
  DO $$ BEGIN RAISE EXCEPTION 'Unexpected database. Check the dedicated database name.'; END $$;
\endif

-- Serialize even the first invocation, before schema_migrations exists.
SELECT pg_advisory_xact_lock(2027, 404);

CREATE TABLE IF NOT EXISTS schema_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);
DO $$
BEGIN
  IF EXISTS (SELECT FROM schema_migrations WHERE version NOT BETWEEN 1 AND 4)
     OR (SELECT count(*) <> coalesce(max(version),0) FROM schema_migrations) THEN
    RAISE EXCEPTION 'Unexpected migration history. Review before continuing.';
  END IF;
END $$;
SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 1) AS pending \gset
\if :pending
  \ir migrations/001_catalog.sql
  INSERT INTO schema_migrations(version) VALUES (1);
\endif
SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 2) AS pending \gset
\if :pending
  \ir migrations/002_accounts_orders.sql
  INSERT INTO schema_migrations(version) VALUES (2);
\endif
SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 3) AS pending \gset
\if :pending
  \ir migrations/003_home.sql
  INSERT INTO schema_migrations(version) VALUES (3);
\endif
\ir seed.sql
SELECT NOT EXISTS (SELECT FROM schema_migrations WHERE version = 4) AS pending \gset
\if :pending
  \ir migrations/004_demo_prices.sql
  INSERT INTO schema_migrations(version) VALUES (4);
\endif
DROP VIEW pg_temp.demo_prices;
COMMIT;
