package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		path string
		err  error
		code int
		body string
	}{
		{"/api/health", errors.New("offline"), 200, `{"status":"ok"}`},
		{"/api/ready", nil, 200, `{"database":"connected"}`},
		{"/api/ready", errors.New("secret"), 503, `{"database":"unavailable"}`},
	} {
		w := httptest.NewRecorder()
		routes(nil, func(context.Context) error { return tc.err }).ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.code || w.Body.String() != tc.body+"\n" {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestAPIResponses(t *testing.T) {
	handler := routes(nil, nil)
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/api/cart?ids=1,1", 400}, {"GET", "/api/auth/session", 401},
		{"GET", "/api", 404}, {"GET", "/api/missing", 404}, {"GET", "/api/products/a/b", 404},
		{"POST", "/api/products", 405}, {"GET", "/api/products?min=5&max=3", 400},
		{"GET", "/api/products?sort=bogus", 400}, {"GET", "/api/products?max=1.234", 400},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.code || w.Header().Get("Content-Type") != "application/json" || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
}

func TestDirectLinks(t *testing.T) {
	t.Chdir("../..")
	if _, err := os.Stat("web/dist/index.html"); err != nil {
		t.Skip("Build web first")
	}
	for _, path := range []string{"/", "/login", "/register", "/cart", "/checkout", "/orders", "/orders/42", "/store?q=orbit", "/products/neon-narrows"} {
		w := httptest.NewRecorder()
		routes(nil, nil).ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), `id="root"`) {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func TestBuiltCovers(t *testing.T) {
	t.Chdir("../..")
	if _, err := os.Stat("web/dist/index.html"); err != nil {
		t.Skip("Build web first")
	}
	files, err := filepath.Glob("web/covers/*.webp")
	if err != nil || len(files) != 30 {
		t.Fatal("Expected 30 source covers", err)
	}
	server := routes(nil, nil)
	for _, file := range files {
		slug := strings.TrimSuffix(filepath.Base(file), ".webp")
		assets, err := filepath.Glob("web/dist/assets/" + slug + "-*.webp")
		if err != nil || len(assets) != 1 {
			t.Fatalf("Expected one built cover for %s", slug)
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, httptest.NewRequest("GET", "/assets/"+filepath.Base(assets[0]), nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/webp" || !bytes.Equal(source, w.Body.Bytes()) {
			t.Errorf("Unexpected response for %s: %d %s", slug, w.Code, w.Header().Get("Content-Type"))
		}
	}
}

func TestDeploymentConfig(t *testing.T) {
	t.Setenv("PGSSLMODE", "")
	for _, tc := range []struct {
		url           string
		hosted, valid bool
	}{
		{"", true, false},
		{"postgres://localhost:5432/market_demo_2027?sslmode=disable", false, true},
		{"postgres://example.invalid/demo_hosted?sslmode=disable", true, false},
		{"postgres://example.invalid/demo_hosted?sslmode=prefer", true, false},
		{"postgres://example.invalid/demo_hosted?sslmode=require", true, true},
	} {
		cfg, err := databaseConfig(tc.url, tc.hosted)
		if (err == nil) != tc.valid {
			t.Fatalf("hosted=%t valid=%t got %v", tc.hosted, tc.valid, err)
		}
		if tc.valid && tc.hosted && (cfg.ConnConfig.Database != "demo_hosted" || cfg.MaxConns != 6) {
			t.Fatal("hosted configuration")
		}
	}
}

func TestPublicFiles(t *testing.T) {
	t.Chdir("../..")
	if _, err := os.Stat("web/dist/index.html"); err != nil {
		t.Skip("Build web first")
	}
	h := routes(nil, nil)
	for _, path := range []string{"/assets/", "/.env", "/AI_CHAT_HISTORY.md", "/docs/artwork/batch-1.png", "/db/seed.sql", "/web/src/main.tsx", "/go.mod"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Errorf("%s returned %d", path, w.Code)
		}
	}
	html, err := os.ReadFile("web/dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{"css", "js"} {
		files, err := filepath.Glob("web/dist/assets/index-*." + ext)
		if err != nil || len(files) != 1 {
			t.Fatal("missing or ambiguous asset", ext)
		}
		path := "/assets/" + filepath.Base(files[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !bytes.Contains(html, []byte(path)) {
			t.Fatal("missing asset", ext)
		}
	}
}

func TestDatabaseReadiness(t *testing.T) {
	if os.Getenv("TEST_MARKET_DB") != "1" {
		t.Skip("requires local PostgreSQL")
	}
	cfg, err := databaseConfig(os.Getenv("DATABASE_URL"), false)
	if err != nil || cfg.ConnConfig.Host != "localhost" || cfg.ConnConfig.Database != "market_demo_2027" {
		t.Fatal("expected localhost demo")
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal("could not initialize local pool")
	}
	defer pool.Close()
	w := httptest.NewRecorder()
	routes(pool, checkDatabase(pool)).ServeHTTP(w, httptest.NewRequest("GET", "/api/ready", nil))
	if w.Code != 200 {
		t.Fatal("local demo schema is not ready")
	}
}
