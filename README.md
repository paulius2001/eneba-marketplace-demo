# Eneba Demo

An unofficial internship assignment built with React, TypeScript, Go and PostgreSQL. Compare fictional sellers, pick an offer, simulate payment and retrieve the same demo key from order history after signing back in. No money changes hands. Use a fictional email and a unique password. Never enter payment details.

## Try the purchase flow

1. Search for `frostlne` to try typo tolerance. Open the store, filter by platform, region and price, then sort by starting price.
2. Open Orbit Orchard. Compare four offers and the median marker. Add two different sellers to the cart. A single offer can be purchased once per order.
3. Continue to checkout. Register with a fictional address and a password of 15–128 characters. The browser keeps your cart.
4. Simulate a decline. The cart stays intact. Approve a second attempt, copy a key, then sign out and back in to view the receipt in Orders.
5. The homepage ranks completed order items. With no sales it explains why it shows the lowest starting prices instead.

## Run locally

Run commands from the repository root. The tested environment used Go 1.27.5 (module minimum 1.26), Node 26.15.0, npm 11 and PostgreSQL 19 with psql and pg_trgm. The examples use a macOS or Linux shell and a local PostgreSQL role matching the OS user. Start PostgreSQL first. Postgres.app users can add its tools to PATH with `export PATH="/Applications/Postgres.app/Contents/Versions/latest/bin:$PATH"`.

### Database

Use a dedicated database. On first setup only, run the following and stop if creation fails. Do not reuse an unrelated database.

```sh
export PGHOST=localhost PGPORT=5432 PGUSER="$(id -un)"
pg_isready
createdb market_demo_2027
```

With those settings, run the setup wrapper and the read-only verification script. Existing project databases can rerun the wrapper without recreation.

```sh
psql -X -P pager=off -d market_demo_2027 -f db/setup.sql
psql -X -P pager=off -d market_demo_2027 -f db/verify.sql
```

Look for COMMIT, pg_trgm, migrations 1–4, 30 products, 4 sellers, 120 offers, 30 listings and zero inconsistent products on the original seed. Confirm both sample banner dates and the seller price examples.

The wrapper checks the database name, serializes setup with a transaction-level lock, checks the migration sequence and stops on errors. It applies pending SQL in order and inserts missing demo rows. Migration 004 needs the temporary price mapping created by the seed. It changes only active seed offers still at their original formula prices. Intentional edits matching those prices cannot be distinguished. Repeated setup can advance identity sequences and restore missing demo rows. Do not run individual fragments. The service never seeds on startup.

### Build and start

On a fresh copy restore the locked dependencies. The frontend build needs development dependencies.

```sh
npm --prefix web ci --include=dev --ignore-scripts
go mod download
npm --prefix web run build
```

In each new shell, set the connection string or supply your own local credentials privately. Go reads the environment directly. The example disables TLS only for loopback development. There is no dotenv loader.

```sh
export DATABASE_URL="postgres://$(id -un)@localhost:5432/market_demo_2027?sslmode=disable"
export PORT=8080
go run ./cmd/server
```

Open [the local store](http://127.0.0.1:8080). Stop with Control-C. For frontend development run `npm --prefix web run dev` in a second shell. Vite proxies /api to Go on port 8080. Rebuild before testing the Go-served site.

| Setting | Purpose |
| --- | --- |
| DATABASE_URL | Required PostgreSQL connection. Keep actual credentials out of source, logs and chat. |
| PORT | Defaults to 8080 locally. Render supplies its own port. |
| RENDER | Render sets this to true. Enables binding to 0.0.0.0, Secure cookies, a six-connection pool and a required TLS configuration. Leave unset locally. |
| COOKIE_SECURE | Set true for other HTTPS hosts. Render always uses Secure. |
| TEST_MARKET_DB | Local tests only. Set to 1 for the dedicated local database. |

## Architecture and decisions

- **web/src** contains the React pages, shared navigation, API calls and styling. Ordinary links and URL filters support refreshes and direct links. Dropdowns apply immediately, price typing waits 300 ms and search suggestions wait 220 ms. Obsolete requests are cancelled.
- **cmd/server** serves the compiled web/dist assets and known page routes alongside the JSON API. GET /api/health checks the process. GET /api/ready checks database connectivity, migration records, the extension and key storefront data. Run db/verify.sql for detailed integrity checks.
- **internal/catalog** serves GET /api/home, /api/products and /api/products/{slug}. One REST response combines independent banner, featured and sales queries from the same database. The December campaign switches at 2027-01-01 00:00 Vilnius time. Snow stays year-round and stops with reduced motion or a hidden tab.
- **db** distinguishes a product (title, edition as part of the title, platform and region) from a seller’s offer. Each seller can list a product once. The catalog view takes the minimum active price for display, filtering and sorting. Prices are integer euro cents. Exact, prefix and substring matches rank ahead of pg_trgm word similarity. A 0.35 threshold is a heuristic for the small English catalog.
- **internal/auth** handles POST /api/auth/register, /login and /logout under the same prefix and GET /api/auth/session. Argon2id uses a fresh salt, 19 MiB, two passes and one lane. Registration creates the first session atomically. PostgreSQL stores only the SHA-256 digest of a random session token. Sessions expire after seven days. Logout revokes the current session.
- **internal/cart** resolves GET /api/cart?ids=... against active offers. Local storage holds IDs and last-seen cents for change notices. Unavailable offers are excluded. The chart compares active offers from zero to the highest price. Spread is highest minus lowest. Potential savings are median minus lowest, rounded for display.
- **internal/orders** handles POST /api/checkout and owner-scoped GET /api/orders and /api/orders/{id}. The session identifies the buyer. A buyer header guards against stale tabs. PostgreSQL serializes purchases per buyer and locks offers for review. Price changes require confirmation. Approvals save the order, price and seller snapshots, and unique random 128-bit DEMO- keys in one transaction. Repeated key collisions roll back the purchase.
- The browser retains an uncertain request for retry. The unique buyer and checkout UUID pair identifies a committed purchase. Matching retries recover its receipt before checking current offers. A different payload with that ID conflicts. A new UUID is a new intent. Check history before starting over. Declines create no order.

## Tests

Build web/dist first so direct route and asset tests run. These commands use the installed toolchain.

```sh
node --test web/*.test.mjs
go test -count=1 -v ./...
go vet ./...
go mod verify
```

The ordinary Go suite skips four live tests. The race detector is optional on supported systems. With the local environment above and the original demo seed, review the database tests before enabling them.

```sh
go test -race -count=1 ./...
TEST_MARKET_DB=1 go test -count=1 -v ./...
```

The live tests require localhost and market_demo_2027. The catalog and readiness tests are read-only. The session test uses temporary tables and rolls back, including a forced session failure. The purchase test creates a random checkout_test_ schema for concurrent connections, copies definitions with LIKE INCLUDING ALL and drops only that schema on cleanup. Foreign keys are not copied. Forced termination can leave the test schema behind. Never enable these tests on a hosted service.

### Browser checks

- Refresh a product and an order directly. In a second profile verify that another buyer’s order API returns 404. Guests should receive 401. Check that the same receipt and key survive a restart.
- For an unavailable offer, append `{"id":9007199254740991,"seen":100}` to the existing market.cart.v1 array in browser local storage. Reload checkout, verify payment is blocked and remove the entry. Change one saved seen price by one cent to check explicit acknowledgement without changing the database.
- Check keyboard focus, narrow layouts, suggestions, seller actions and reduced motion. All actions move beneath seller and price at a seller-column width of 26rem or less. Check the console for CSP violations on the Go-served pages.

## Deploy on Render

Use one **Free** Render Postgres database and one **Free** Go web service in the same region and account. Check the [free plan limits](https://render.com/docs/free) before provisioning. Free web services sleep after 15 idle minutes. Free databases expire 30 days after creation. Record the expiration date for reviewers. Stay within free usage and build quotas. Do not select paid options.

1. Create a dedicated empty Free PostgreSQL database with [pg_trgm support](https://render.com/docs/postgresql-extensions). Use the actual database name from its connection details, which may differ from its display name. Restrict external access to your current IP for setup.
2. Initialize once from your computer using the **external** hostname, port, user and database from [Render’s connection details](https://render.com/docs/postgresql-creating-connecting). In the following commands replace the four placeholder values. Use a current psql client with system trust support. Enter the database password only at the private prompt. Do not put the connection URL or password into shell history. Stop on any certificate, database-name or setup error.

```sh
DB_HOST='EXTERNAL_HOSTNAME'
DB_PORT='5432'
DB_USER='DATABASE_USER'
DB_NAME='ACTUAL_DATABASE_NAME'
PGSSLMODE=verify-full PGSSLROOTCERT=system psql -X -W -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -v expected_db="$DB_NAME" -P pager=off -f db/setup.sql
PGSSLMODE=verify-full PGSSLROOTCERT=system psql -X -W -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" -d "$DB_NAME" -P pager=off -f db/verify.sql
```

3. Confirm COMMIT and the verification results above. The expected_db argument overrides the local default and must match the connected database. Independently check the chosen host and name first. Disable external database access after setup. The service uses Render’s internal connection.
4. Create a [web service](https://render.com/docs/web-services) from the GitHub repository. Select the Go runtime and Free instance. Leave the root directory blank. The repository root must contain go.mod, cmd, internal, db and web. [Render’s native runtimes](https://render.com/docs/native-runtimes) include Node and npm. Set NODE_VERSION to 26.15.0. Set DATABASE_URL privately to the **internal** URL with sslmode=require. Append `?sslmode=require` when there is no query, or use `&sslmode=require` when other parameters exist. Replace any existing sslmode. Internal TLS encrypts traffic without verifying the self-signed server certificate.
5. Set the build command to the following single line.

```sh
npm --prefix web ci --include=dev --ignore-scripts && npm --prefix web run build && go build -mod=readonly -trimpath -o server ./cmd/server
```

6. Set the start command to `./server` and the health check path to `/api/ready`. Leave PORT and RENDER to the platform. Keep local cache variables, GOPROXY=off and test flags out of hosted settings. Use HTTPS. Verify /api/ready, /store, /products/orbit-orchard and /orders in a top-level browser tab. Complete the demo flow with a fresh test account and verify history after redeploy.

## Security and scope

The same-origin service uses HttpOnly SameSite=Lax cookies, a required custom write header, Origin checks, parameterized SQL and allowlisted sort options. The Go service sends CSP and denies framing. Vite development pages do not receive the Go page headers. The application caps request sizes and records selected security events without raw credentials or payloads.

Limits are process-local. Search and filtering share 120 requests per connecting IP per minute. Login and registration share eight attempts per email and 30 per connecting IP per minute. A proxy may group visitors into the same quota. Counters reset on restart. Distributed abuse and resource exhaustion remain possible.

This is a demo. Carts persist across sign-out on the same browser. Account conflicts can reveal registered addresses. Email verification, password recovery, seller management, real inventory and payment services are outside scope. Demo keys are stored in readable form for retrieval. Catalog and order history are unpaginated. Successful manual purchases persist.

## AI usage and artwork

AI assisted with planning, implementation, review and tests. The author supplied 30 AI-generated covers and manually tested the application. The local 4:5 WebPs in web/covers are named by product slug, cropped without scaling to 452 × 565 pixels and encoded at quality 85. The shared cover component falls back to original SVG illustrations when an image is unavailable.
