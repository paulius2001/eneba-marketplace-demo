package orders

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"market/internal/auth"
)

func Register(mux *http.ServeMux, pool *pgxpool.Pool, sessions *auth.Service) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		send := func(status int, data any) { w.WriteHeader(status); json.NewEncoder(w).Encode(data) }
		fail := func(status int, msg string) { send(status, map[string]string{"error": msg}) }
		checkout := r.URL.Path == "/api/checkout"
		method := "GET"
		if checkout {
			method = "POST"
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			fail(405, "Unsupported method")
			return
		}
		if checkout && !sessions.WriteAllowed(r) {
			fail(403, "Request origin rejected")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		buyer, err := sessions.Current(r.WithContext(ctx))
		if errors.Is(err, pgx.ErrNoRows) {
			fail(401, "Sign in to continue.")
			return
		}
		if err != nil {
			fail(503, "Cannot verify session.")
			return
		}
		if checkout {
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if media != "application/json" {
				fail(415, "Expected JSON")
				return
			}
			var input Request
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
				fail(400, invalid.Error())
				return
			}
			// The session determines ownership. Reject a tab left open across account switches.
			if r.Header.Get("X-Market-Buyer") != strconv.FormatInt(buyer.ID, 10) {
				fail(401, "Account changed. Reload checkout.")
				return
			}
			o, err := purchase(ctx, pool, buyer.ID, input, demoKey)
			switch err {
			case nil:
				send(200, o)
			case invalid:
				fail(400, err.Error())
			case declined:
				fail(402, err.Error())
			case conflict, changed, unavailable:
				fail(409, err.Error())
			default:
				fail(503, "Payment result uncertain. Retry this same request.")
			}
			return
		}
		var id int64
		if raw := r.PathValue("id"); raw != "" {
			id, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || id < 1 {
				fail(404, "Order not found.")
				return
			}
		}
		list, err := history(ctx, pool, buyer.ID, id)
		if err != nil {
			fail(503, "Could not load orders.")
			return
		}
		if id == 0 {
			send(200, list)
		} else if len(list) == 0 {
			fail(404, "Order not found.")
		} else {
			send(200, list[0])
		}
	}
	for _, route := range []string{"/api/checkout", "/api/orders", "/api/orders/{id}"} {
		mux.HandleFunc(route, handler)
	}
}
