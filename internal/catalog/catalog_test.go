package catalog

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"market/internal/cart"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPrice(t *testing.T) {
	for s, want := range map[string]int{"": 42, "0": 0, "1.7": 170, "12.34": 1234, "1.": 100} {
		if n, err := price(s, 42); err != nil || n != want {
			t.Errorf("%s: %d %v", s, n, err)
		}
	}
	for _, s := range []string{"-1", "1.234", "3.4.5", "nan", "9999999999999"} {
		if _, err := price(s, 42); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}

// Opt in only against the seeded local demo. All queries are read-only.
func TestSeededCatalog(t *testing.T) {
	if os.Getenv("TEST_MARKET_DB") != "1" {
		t.Skip("set TEST_MARKET_DB=1 for local Postgres")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || cfg.ConnConfig.Database != "market_demo_2027" || cfg.ConnConfig.Host != "localhost" {
		t.Fatal("Expected local market_demo_2027")
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, field := range []string{"platform", "region"} {
		result, err := Search(ctx, pool, url.Values{field: {"Demo O'Brien % _"}})
		if err != nil || len(result.Items) != 0 {
			t.Fatalf("expected literal %s comparison: %v", field, err)
		}
	}
	home, err := Home(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if len(home) != 3 || len(home[1].Items) != 4 || len(home[2].Items) == 0 {
		t.Fatal("Unexpected homepage blocks")
	}
	all, err := Search(ctx, pool, url.Values{"sort": {"price"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Items) != 30 {
		t.Fatal("Expected 30 products")
	}
	for i, g := range all.Items {
		if i > 0 && g.Price < all.Items[i-1].Price {
			t.Fatal("Price sort failed")
		}
	}
	for _, q := range []string{"frost", "frostlne"} {
		r, err := Search(ctx, pool, url.Values{"q": {q}, "suggest": {"1"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Items) == 0 || r.Items[0].Slug != "frostline-express" {
			t.Errorf("Search failed for %s", q)
		}
	}
	d, err := Get(ctx, pool, "neon-narrows")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Offers) != 4 || d.Price != d.Offers[0].Price {
		t.Fatal("Unexpected offers")
	}
	prices := d.Offers
	if prices[3].Price-prices[2].Price == prices[1].Price-prices[0].Price {
		t.Fatal("expected nonuniform demo prices after migration 004")
	}
	quote, err := cart.Resolve(ctx, pool, []int64{prices[1].ID, 9007199254740991, prices[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(quote.Items) != 3 || quote.Items[1].Available || quote.Items[0].Seller != prices[1].Seller || quote.Total != int64(prices[0].Price+prices[1].Price) {
		t.Fatal("cart availability or total")
	}
}

func TestSearchInputBounds(t *testing.T) {
	for _, v := range []url.Values{
		{"sort": {"price DESC"}},
		{"sort": {"title,slug"}},
		{"q": {"a\x00b"}},
		{"q": {strings.Repeat("a", 201)}},
		{"region": {"bad\x00value"}},
		{"platform": {strings.Repeat("b", 101)}},
	} {
		if _, err := Search(context.Background(), nil, v); err != ErrFilter {
			t.Fatal("invalid filter accepted")
		}
	}
}
