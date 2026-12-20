package orders

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"market/internal/auth"
)

// Concurrent connections need shared tables. Never put public on the test search path.
func TestDatabasePurchases(t *testing.T) {
	if os.Getenv("TEST_MARKET_DB") != "1" {
		t.Skip("requires local PostgreSQL")
	}
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || cfg.ConnConfig.Host != "localhost" || cfg.ConnConfig.Database != "market_demo_2027" {
		t.Fatal("expected localhost demo")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	schema := fmt.Sprintf("checkout_test_%x", randBytes()[:16])
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	cfg.MaxConns = 6
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := pool.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("cleanup %s: %v", schema, err)
		}
	}()
	for _, name := range []string{"users", "sessions", "orders", "order_items", "products", "sellers", "offers"} {
		exec("CREATE TABLE " + schema + "." + name + " (LIKE public." + name + " INCLUDING ALL)")
	}
	exec(`INSERT INTO users(email,password_hash) VALUES ('a@example.com','test'),('b@example.com','test');
 INSERT INTO products(slug,title,platform,region,description) VALUES ('sky','Sky','PC','Global','Test');
 INSERT INTO sellers(name) VALUES ('First'),('Second');
 INSERT INTO offers(product_id,seller_id,price_cents) VALUES(1,1,499),(1,2,799)`)
	count := func(wantOrders, wantItems int) {
		t.Helper()
		var orders, items int
		err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM orders),(SELECT count(*) FROM order_items)").Scan(&orders, &items)
		if err != nil || orders != wantOrders || items != wantItems {
			t.Fatalf("orders=%d items=%d err=%v", orders, items, err)
		}
	}
	attempt := func(r Request, want error) {
		t.Helper()
		if _, err := purchase(ctx, pool, 1, r, demoKey); err != want {
			t.Fatalf("want %v got %v", want, err)
		}
	}
	r := sample()
	r.Outcome = "decline"
	attempt(r, declined)
	r = sample()
	exec("UPDATE offers SET price_cents=500 WHERE id=1")
	attempt(r, changed)
	exec("UPDATE offers SET price_cents=499,active=false WHERE id=1")
	attempt(r, unavailable)
	exec("UPDATE offers SET active=true WHERE id=1")
	count(0, 0)

	// Force repeated conflicts on the second key after one successful item.
	calls := 0
	_, err = purchase(ctx, pool, 1, r, func() string { calls++; return "DEMO-SAME" })
	if err == nil || calls != 5 {
		t.Fatal("expected collision rollback", calls, err)
	}
	count(0, 0)

	type result struct {
		o   Order
		err error
	}
	results := make(chan result, 6)
	start := make(chan struct{})
	for range 6 {
		go func() {
			<-start
			o, err := purchase(ctx, pool, 1, sample(), demoKey)
			results <- result{o, err}
		}()
	}
	close(start)
	var first Order
	for range 6 {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		o := got.o
		if len(o.Items) != 2 || o.Total != 1298 || o.Items[0].Key == o.Items[1].Key {
			t.Fatal("order contents")
		}
		if first.ID != 0 && (o.ID != first.ID || o.Items[0].Key != first.Items[0].Key) {
			t.Fatal("duplicate purchase")
		}
		first = o
	}
	count(1, 2)
	other := sample()
	other.Items = other.Items[:1]
	attempt(other, conflict)

	second := sample()
	second.Checkout = "2247f7cb-7780-4b79-9c31-71feb5eed456"
	calls = 0
	newer, err := purchase(ctx, pool, 1, second, func() string {
		calls++
		if calls == 1 {
			return first.Items[0].Key
		}
		return demoKey()
	})
	if err != nil || calls != 3 {
		t.Fatal("single collision retry", err)
	}
	count(2, 4)
	exec("UPDATE offers SET price_cents=999,active=false")
	exec("UPDATE products SET title='Renamed'")
	exec("UPDATE sellers SET name='Updated' WHERE id=1")
	replay, err := purchase(ctx, pool, 1, sample(), demoKey)
	if err != nil || replay.ID != first.ID || replay.Items[0] != first.Items[0] {
		t.Fatal("lost response recovery", err)
	}
	list, err := history(ctx, pool, 1, 0)
	if err != nil || len(list) != 2 || list[0].ID != newer.ID || list[1].Items[0].Price != 499 || list[1].Items[0].Title != "Sky" || list[1].Items[0].Seller != "First" {
		t.Fatal("history snapshots", err)
	}

	mux := http.NewServeMux()
	Register(mux, pool, auth.New(pool, false))
	for _, buyer := range []int{1, 2} {
		raw := randBytes()
		digest := sha256.Sum256(raw)
		exec("INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')", digest[:], buyer)
		// Replay through the real HTTP entry point after all offers have been withdrawn.
		post := func(expectedBuyer string, body string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("POST", "/api/checkout", strings.NewReader(body))
			r.AddCookie(&http.Cookie{Name: "market_session", Value: base64.RawURLEncoding.EncodeToString(raw)})
			r.Header.Set("X-Market-Request", "1")
			r.Header.Set("X-Market-Buyer", expectedBuyer)
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w
		}
		body, err := json.Marshal(sample())
		if err != nil {
			t.Fatal(err)
		}
		wPost := post("1", string(body))
		if buyer == 1 {
			if wPost.Code != 200 || !strings.Contains(wPost.Body.String(), first.Items[0].Key) {
				t.Fatal("HTTP replay", wPost.Code)
			}
			if post("1", strings.Replace(string(body), "{", "{\"total\":1,", 1)).Code != 400 {
				t.Fatal("client total accepted")
			}
		} else {
			if wPost.Code != 401 {
				t.Fatal("cross-account retry")
			}
			if post("2", string(body)).Code != 409 {
				t.Fatal("unavailable offers should block a new buyer")
			}
		}
		count(2, 4)
		get := func(path string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", path, nil)
			r.AddCookie(&http.Cookie{Name: "market_session", Value: base64.RawURLEncoding.EncodeToString(raw)})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			return w
		}
		w := get(fmt.Sprintf("/api/orders/%d", first.ID))
		if buyer == 1 {
			var receipt Order
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &receipt) != nil || len(receipt.Items) != 2 || receipt.Items[0].Key != first.Items[0].Key {
				t.Fatal("owner receipt")
			}
		} else if w.Code != 404 || strings.Contains(w.Body.String(), "DEMO-") || strings.TrimSpace(get("/api/orders").Body.String()) != "[]" {
			t.Fatal("foreign order exposed")
		}
	}
}
func randBytes() []byte { raw := make([]byte, 32); rand.Read(raw); return raw }
