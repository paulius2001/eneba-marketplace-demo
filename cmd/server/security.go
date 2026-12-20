package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// All scripts and styles are built locally. The select arrow uses an embedded SVG.
const policy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

type window struct {
	mu     sync.Mutex
	reset  time.Time
	counts map[string]int
}

func (w *window) allow(key string, limit int, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !now.Before(w.reset) {
		w.reset = now.Add(time.Minute)
		w.counts = make(map[string]int)
	}
	n := w.counts[key]
	if n >= limit || (n == 0 && len(w.counts) >= 4096) {
		return false
	}
	w.counts[key] = n + 1
	return true
}

type apiResponse struct {
	http.ResponseWriter
	status int
}

func (w *apiResponse) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
func (w *apiResponse) reject(code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// Use only fixed labels. Never include request data or raw database errors.
func event(path string, status int) string {
	switch status {
	case 401:
		if path == "/api/auth/login" {
			return "login_rejected"
		}
	case 403:
		return "access_rejected"
	case 409:
		if path == "/api/checkout" {
			return "checkout_conflict"
		}
	case 413, 414:
		return "request_too_large"
	case 429:
		return "rate_limited"
	}
	return ""
}

func protect(next http.Handler, logger *log.Logger) http.Handler {
	var searches, events window
	return http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		h := out.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w := &apiResponse{ResponseWriter: out}
		path := r.URL.Path
		if strings.HasPrefix(path, "/api/") {
			h.Set("Cache-Control", "no-store")
			defer func() {
				if name := event(path, w.status); name != "" && events.allow(name, 20, time.Now()) {
					logger.Printf("security event=%s status=%d", name, w.status)
				}
			}()
		}
		if len(r.RequestURI) > 8192 {
			w.reject(http.StatusRequestURITooLong, "Request URL too long.")
			return
		}
		if path == "/api/products" {
			// Only the TCP peer is known here. Never trust arbitrary forwarded headers.
			peer, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				peer = "unknown"
			}
			if !searches.allow(peer, 120, time.Now()) {
				h.Set("Retry-After", "60")
				w.reject(429, "Too many searches. Please try again in one minute.")
				return
			}
		}
		// Bound both declared and streaming bodies before JSON decoding or database work.
		if r.Body != nil && r.Body != http.NoBody {
			var limit int64
			if r.Method == "POST" {
				switch path {
				case "/api/checkout":
					limit = 16384
				case "/api/auth/login", "/api/auth/register", "/api/auth/logout":
					limit = 4096
				}
			}
			if r.ContentLength > limit {
				w.reject(413, "Request body too large.")
				return
			}
			body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
			if err != nil {
				w.reject(400, "Cannot read request body.")
				return
			}
			if int64(len(body)) > limit {
				w.reject(413, "Request body too large.")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		next.ServeHTTP(w, r)
	})
}
