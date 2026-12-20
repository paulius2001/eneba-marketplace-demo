package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSecurityHeaders(t *testing.T) {
	handler := routes(nil, nil)
	for _, path := range []string{"/store", "/api/orders", "/api/health", "/api/unknown"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		h := w.Header()
		csp := h.Get("Content-Security-Policy")
		for _, directive := range []string{"script-src 'self'", "style-src 'self'", "frame-ancestors 'none'", "form-action 'self'", "base-uri 'none'", "object-src 'none'"} {
			if !strings.Contains(csp, directive) {
				t.Fatalf("%s missing %s", path, directive)
			}
		}
		if strings.Contains(csp, "unsafe-") || h.Get("X-Frame-Options") != "DENY" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal(path, h)
		}
	}
}

func TestRequestBounds(t *testing.T) {
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || len(b) != 4096 {
			t.Fatal("valid body was altered")
		}
		w.WriteHeader(204)
	}), log.New(io.Discard, "", 0))
	for _, tc := range []struct {
		path       string
		size, want int
		stream     bool
	}{
		{"/api/auth/login", 4096, 204, false},
		{"/api/auth/login", 4097, 413, false},
		{"/api/auth/register", 4097, 413, true},
		{"/api/checkout", 16385, 413, true},
		{"/api/products?q=" + strings.Repeat("x", 8192), 0, 414, false},
	} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader(strings.Repeat("x", tc.size)))
		if tc.stream {
			r.ContentLength = -1
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(w.Code, tc.want)
		}
	}
}

func TestSearchLimit(t *testing.T) {
	var l window
	now := time.Now()
	if !l.allow("peer", 1, now) || l.allow("peer", 1, now) || !l.allow("peer", 1, now.Add(time.Minute)) {
		t.Fatal("window reset")
	}
	handler := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }), log.New(io.Discard, "", 0))
	send := func(addr, path, forwarded string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = addr
		r.Header.Set("X-Forwarded-For", forwarded)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for range 120 {
		if send("192.0.2.1:123", "/api/products?suggest=1", "").Code != 204 {
			t.Fatal("early limit")
		}
	}
	w := send("192.0.2.1:456", "/api/products?q=game", "192.0.2.2")
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatal("expected throttling")
	}
	if send("192.0.2.2:456", "/api/products", "").Code != 204 || send("192.0.2.1:456", "/api/products/game", "").Code != 204 {
		t.Fatal("unrelated traffic blocked")
	}
}

func TestSecurityEventPrivacy(t *testing.T) {
	var output bytes.Buffer
	h := protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }), log.New(&output, "", 0))
	for range 30 {
		r := httptest.NewRequest("POST", "/api/auth/login?email=private", strings.NewReader("private password"))
		r.Header.Set("Cookie", "market_session=private")
		r.Header.Set("Authorization", "Bearer private")
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	if output.String() != strings.Repeat("security event=access_rejected status=403\n", 20) {
		t.Fatal("unexpected security log content or volume")
	}
}
