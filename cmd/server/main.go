package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"market/internal/auth"
	"market/internal/cart"
	"market/internal/catalog"
	"market/internal/orders"
)

func routes(pool *pgxpool.Pool, ready func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	sessions := auth.New(pool, os.Getenv("RENDER") == "true" || os.Getenv("COOKIE_SECURE") == "true")
	mux.Handle("/api/auth/", sessions)
	orders.Register(mux, pool, sessions)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("GET /api/ready", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if ready(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, `{"database":"unavailable"}`)
			return
		}
		fmt.Fprintln(w, `{"database":"connected"}`)
	})
	return protect(marketplace(mux, pool), log.Default())
}

func databaseConfig(raw string, hosted bool) (*pgxpool.Config, error) {
	if raw == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	if hosted {
		if cfg.ConnConfig.TLSConfig == nil || len(cfg.ConnConfig.Fallbacks) > 0 {
			return nil, errors.New("use a single Render internal database URL with sslmode=require")
		}
		cfg.MaxConns = 6
	}
	return cfg, nil
}

func checkDatabase(pool *pgxpool.Pool) func(context.Context) error {
	return func(ctx context.Context) error {
		var ok bool
		err := pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM schema_migrations WHERE version BETWEEN 1 AND 4)=4
			AND EXISTS (SELECT FROM pg_extension WHERE extname='pg_trgm')
			AND EXISTS (SELECT FROM catalog)
			AND EXISTS (SELECT FROM home_blocks)
			AND to_regclass('sessions') IS NOT NULL AND to_regclass('order_items') IS NOT NULL`).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("incomplete database setup")
		}
		return nil
	}
}

func main() {
	hosted := os.Getenv("RENDER") == "true"
	if _, err := os.Stat("web/dist/index.html"); err != nil {
		log.Fatal("build web/dist first and start from the project root")
	}
	cfg, err := databaseConfig(os.Getenv("DATABASE_URL"), hosted)
	if err != nil {
		log.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		log.Fatal("Invalid database configuration")
	}
	defer pool.Close()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	host := "127.0.0.1"
	if hosted {
		host = "0.0.0.0"
	}
	server := http.Server{
		Addr: host + ":" + port, Handler: routes(pool, checkDatabase(pool)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10,
	}
	log.Print("Listening on ", server.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func marketplace(mux *http.ServeMux, pool *pgxpool.Pool) http.Handler {
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(code int, msg string) {
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			fail(405, "Only GET and HEAD are supported")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var data any
		var err error
		switch r.URL.Path {
		case "/api/cart":
			ids, parseErr := cart.Parse(r.URL.Query().Get("ids"))
			if parseErr != nil {
				fail(400, parseErr.Error())
				return
			}
			data, err = cart.Resolve(ctx, pool, ids)
		case "/api/home":
			data, err = catalog.Home(ctx, pool)
		case "/api/products":
			data, err = catalog.Search(ctx, pool, r.URL.Query())
		default:
			slug := strings.TrimPrefix(r.URL.Path, "/api/products/")
			if slug == "" || strings.ContainsAny(slug, "/\x00") {
				fail(404, "Unknown API route")
				return
			}
			data, err = catalog.Get(ctx, pool, slug)
		}
		switch {
		case errors.Is(err, catalog.ErrFilter):
			fail(400, err.Error())
		case errors.Is(err, pgx.ErrNoRows):
			fail(404, "Game not found")
		case err != nil:
			log.Printf("catalog request failed: %T", err)
			fail(503, "Marketplace temporarily unavailable. Please try again.")
		default:
			json.NewEncoder(w).Encode(data)
		}
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		fmt.Fprintln(w, `{"error":"Unknown API route"}`)
	})
	page := func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "web/dist/index.html") }
	for _, path := range []string{"GET /{$}", "GET /store", "GET /login", "GET /register", "GET /cart", "GET /checkout", "GET /orders", "GET /orders/{id}", "GET /products/{slug}"} {
		mux.HandleFunc(path, page)
	}
	assets := http.FileServer(http.Dir("web/dist"))
	mux.Handle("GET /assets/{file}", assets)
	return mux
}
