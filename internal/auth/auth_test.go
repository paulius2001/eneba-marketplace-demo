package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const sample = "test password for demo"

func TestPassword(t *testing.T) {
	a, b := hash(sample), hash(sample)
	if a == b || !matches(sample, a) || matches("wrong", a) || matches(sample, "bad") {
		t.Fatal("password verification")
	}
	c := credentials{"  Test@Example.COM ", sample}
	if !c.valid() || c.Email != "test@example.com" {
		t.Fatal("normalization")
	}
	for _, bad := range []credentials{{"invalid", sample}, {"name@example.com", "short"}, {"user@bad..com", sample}} {
		if bad.valid() {
			t.Fatal("invalid credentials accepted")
		}
	}
}

func TestSessionCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s := New(nil, secure)
		raw := make([]byte, 32)
		c := s.cookie(base64.RawURLEncoding.EncodeToString(raw))
		if c.Secure != secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 604800 || s.cookie("").MaxAge != -1 {
			t.Fatal("cookie flags")
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(c)
		h := sha256.Sum256(raw)
		if string(s.digest(r)) != string(h[:]) {
			t.Fatal("digest mismatch")
		}
	}
}

func TestGuards(t *testing.T) {
	s := New(nil, false)
	for _, tc := range []struct {
		action, method, header, origin string
		want                           int
	}{
		{"login", "POST", "", "", 403}, {"logout", "POST", "1", "https://other.invalid", 403},
		{"session", "GET", "", "", 401}, {"login", "GET", "", "", 405}, {"login", "POST", "1", "http://example.com", 400},
	} {
		r := httptest.NewRequest(tc.method, "/api/auth/"+tc.action, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-Market-Request", tc.header)
		r.AddCookie(s.cookie("malformed"))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(tc, w.Code)
		}
	}
}

func TestRateLimit(t *testing.T) {
	var l limiter
	now := time.Now()
	for i := 0; i < 8; i++ {
		if !l.allow("localhost:123", "a@example.com", now) {
			t.Fatal(i)
		}
	}
	if l.allow("other:123", "a@example.com", now) || !l.allow("localhost:123", "a@example.com", now.Add(time.Minute)) {
		t.Fatal("window")
	}
}

// Shadow the real account tables with isolated temporary tables.
func TestDatabaseSessions(t *testing.T) {
	if os.Getenv("TEST_MARKET_DB") != "1" {
		t.Skip("requires local PostgreSQL")
	}
	cfg, err := pgx.ParseConfig(os.Getenv("DATABASE_URL"))
	if err != nil || cfg.Database != "market_demo_2027" || cfg.Host != "localhost" {
		t.Fatal("expected localhost demo")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE users (LIKE public.users INCLUDING ALL);
 CREATE TEMP TABLE sessions (LIKE public.sessions INCLUDING ALL);
 SET LOCAL search_path=pg_temp`)
	if err != nil {
		t.Fatal(err)
	}
	s := New(tx, false)
	call := func(action, password string, c *http.Cookie, want int) *http.Cookie {
		t.Helper()
		method := "POST"
		if action == "session" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "/api/auth/"+action, strings.NewReader(`{"email":"Demo@example.com","password":"`+password+`"}`))
		r.Header.Set("X-Market-Request", "1")
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s expected %d got %d %s", action, want, w.Code, w.Body.String())
		}
		if action == "session" && want == 200 && !strings.Contains(w.Body.String(), "demo@example.com") {
			t.Fatal("session identity")
		}
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			return cookies[0]
		}
		return nil
	}
	// A rejected session insert must leave the email free for a clean registration.
	if _, err := tx.Exec(ctx, "ALTER TABLE pg_temp.sessions ADD CONSTRAINT reject_session CHECK (false)"); err != nil {
		t.Fatal(err)
	}
	call("register", sample, nil, 503)
	if _, err := tx.Exec(ctx, "ALTER TABLE pg_temp.sessions DROP CONSTRAINT reject_session"); err != nil {
		t.Fatal(err)
	}
	c := call("register", sample, nil, 200)
	call("register", sample, nil, 409)
	call("session", "", c, 200)
	call("login", sample+"x", nil, 401)
	next := call("login", sample, c, 200)
	call("session", "", c, 401)
	call("session", "", next, 200)
	call("logout", "", next, 200)
	call("session", "", next, 401)
	c = call("login", sample, nil, 200)
	if _, err = tx.Exec(ctx, "UPDATE pg_temp.sessions SET expires_at=now()"); err != nil {
		t.Fatal(err)
	}
	call("session", "", c, 401)
}
