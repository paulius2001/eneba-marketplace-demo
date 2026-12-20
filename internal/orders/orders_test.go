package orders

import (
	"market/internal/auth"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
)

const checkoutID = "5247f7cb-7780-4b79-9c31-71feb5eed456"

func sample() Request { return Request{checkoutID, "approve", []Review{{1, 499}, {2, 799}}} }

func TestCheckoutIdentity(t *testing.T) {
	r := sample()
	o := Order{Items: []Item{{Review: r.Items[0]}, {Review: r.Items[1]}}}
	r.Items[0], r.Items[1] = r.Items[1], r.Items[0]
	if r.validate() != nil || !r.matches(o) {
		t.Fatal("reordered retry")
	}
	r.Items[0].Price++
	if r.matches(o) {
		t.Fatal("different price")
	}
	r = sample()
	r.Items[0].ID = 3
	if r.matches(o) {
		t.Fatal("different offer")
	}
	r = sample()
	r.Outcome = "decline"
	if r.matches(o) {
		t.Fatal("different outcome")
	}
	for _, bad := range []Request{
		{"", "approve", sample().Items}, {checkoutID, "real", sample().Items},
		{checkoutID, "approve", nil}, {checkoutID, "approve", []Review{{1, 5}, {1, 6}}},
		{checkoutID, "approve", []Review{{0, 1}}}, {checkoutID, "approve", []Review{{1, -1}}},
	} {
		if bad.validate() == nil {
			t.Fatal("accepted invalid request", bad)
		}
	}
}

func TestReview(t *testing.T) {
	r := sample()
	items := []Item{{Review: r.Items[0]}, {Review: r.Items[1]}}
	if o, err := review(r, items); err != nil || o.Total != 1298 {
		t.Fatal(o, err)
	}
	if _, err := review(r, items[:1]); err != unavailable {
		t.Fatal("missing offer")
	}
	r.Outcome = "decline"
	if _, err := review(r, items); err != declined {
		t.Fatal("decline")
	}
	items[0].Price++
	if _, err := review(r, items); err != changed {
		t.Fatal("price must be checked first")
	}
}

func TestDemoKeys(t *testing.T) {
	re := regexp.MustCompile("^DEMO-[0-9A-F]{8}(-[0-9A-F]{8}){3}$")
	seen := map[string]bool{}
	for range 500 {
		key := demoKey()
		if !re.MatchString(key) || seen[key] {
			t.Fatal("invalid or duplicate demo key")
		}
		seen[key] = true
	}
}

func TestOrderGuards(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, nil, auth.New(nil, false))
	for _, tc := range []struct {
		method, path, header string
		code                 int
	}{
		{"GET", "/api/orders", "", 401}, {"GET", "/api/orders/1", "", 401},
		{"POST", "/api/checkout", "", 403}, {"POST", "/api/checkout", "1", 401}, {"GET", "/api/checkout", "", 405},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("X-Market-Request", tc.header)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.code || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(tc, w.Code)
		}
	}
}
