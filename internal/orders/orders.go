package orders

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"market/internal/cart"
)

type Review struct {
	ID    int64 `json:"id"`
	Price int64 `json:"price"`
}
type Request struct {
	Checkout string   `json:"checkoutId"`
	Outcome  string   `json:"outcome"`
	Items    []Review `json:"items"`
}
type Item struct {
	Review
	Title    string `json:"title"`
	Platform string `json:"platform"`
	Region   string `json:"region"`
	Seller   string `json:"seller"`
	Key      string `json:"key"`
}
type Order struct {
	ID    int64     `json:"id"`
	Date  time.Time `json:"date"`
	Total int64     `json:"total"`
	Items []Item    `json:"items"`
}

var (
	invalid     = errors.New("Invalid purchase details.")
	conflict    = errors.New("This checkout ID already belongs to a different purchase.")
	changed     = errors.New("An offer changed. Review the current prices before paying.")
	unavailable = errors.New("An offer is no longer available. Review your cart.")
	declined    = errors.New("Simulated payment declined. Your cart is unchanged.")
	uuid        = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
)

func (r Request) validate() error {
	if !uuid.MatchString(r.Checkout) || (r.Outcome != "approve" && r.Outcome != "decline") || len(r.Items) == 0 || len(r.Items) > cart.MaxItems {
		return invalid
	}
	sort.Slice(r.Items, func(i, j int) bool { return r.Items[i].ID < r.Items[j].ID })
	for i, item := range r.Items {
		if item.ID < 1 || item.ID > 1<<53-1 || item.Price < 1 || item.Price > math.MaxInt32 || i > 0 && item.ID == r.Items[i-1].ID {
			return invalid
		}
	}
	return nil
}

// Both lists are sorted by offer ID. No current catalog data is needed for a replay.
func (r Request) matches(o Order) bool {
	if r.Outcome != "approve" || len(r.Items) != len(o.Items) {
		return false
	}
	for i, item := range o.Items {
		if item.Review != r.Items[i] {
			return false
		}
	}
	return true
}

func history(ctx context.Context, db cart.Queryer, buyer, id int64) ([]Order, error) {
	rows, err := db.Query(ctx, `SELECT o.id,o.purchased_at,o.total_cents,i.offer_id,i.product_title,
 i.platform,i.region,i.seller_name,i.price_cents,i.demo_key
 FROM orders o JOIN order_items i ON i.order_id=o.id
 WHERE o.user_id=$1 AND ($2::bigint=0 OR o.id=$2)
 ORDER BY o.purchased_at DESC,o.id DESC,i.offer_id`, buyer, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Order{}
	for rows.Next() {
		var o Order
		var i Item
		if err := rows.Scan(&o.ID, &o.Date, &o.Total, &i.ID, &i.Title, &i.Platform, &i.Region, &i.Seller, &i.Price, &i.Key); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != o.ID {
			list = append(list, o)
		}
		last := &list[len(list)-1]
		last.Items = append(last.Items, i)
	}
	return list, rows.Err()
}

func quote(ctx context.Context, tx pgx.Tx, r Request) (Order, error) {
	ids := make([]int64, len(r.Items))
	for i, x := range r.Items {
		ids[i] = x.ID
	}
	rows, err := tx.Query(ctx, `SELECT o.id,o.price_cents,p.title,p.platform,p.region,s.name
 FROM offers o JOIN products p ON p.id=o.product_id JOIN sellers s ON s.id=o.seller_id
 WHERE o.active AND o.id=ANY($1::bigint[]) ORDER BY o.id FOR SHARE OF o`, ids)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	var o Order
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.Price, &i.Title, &i.Platform, &i.Region, &i.Seller); err != nil {
			return o, err
		}
		o.Items = append(o.Items, i)
	}
	if rows.Err() != nil {
		return o, rows.Err()
	}
	return review(r, o.Items)
}
func review(r Request, items []Item) (Order, error) {
	o := Order{Items: items}
	for _, i := range items {
		o.Total += i.Price
	}
	if len(o.Items) != len(r.Items) {
		return o, unavailable
	}
	if o.Total > math.MaxInt32 {
		return o, invalid
	}
	for i, item := range o.Items {
		if item.Review != r.Items[i] {
			return o, changed
		}
	}
	if r.Outcome == "decline" {
		return o, declined
	}
	return o, nil
}

func demoKey() string {
	var raw [16]byte
	rand.Read(raw[:])
	return fmt.Sprintf("DEMO-%X-%X-%X-%X", raw[:4], raw[4:8], raw[8:12], raw[12:])
}

func insertItem(ctx context.Context, tx pgx.Tx, id int64, item *Item, generate func() string) error {
	for attempt := 0; attempt < 4; attempt++ {
		item.Key = generate()
		result, err := tx.Exec(ctx, `INSERT INTO order_items
 (order_id,offer_id,product_title,platform,region,seller_name,price_cents,demo_key)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (demo_key) DO NOTHING`,
			id, item.ID, item.Title, item.Platform, item.Region, item.Seller, item.Price, item.Key)
		if err != nil {
			return err
		}
		if result.RowsAffected() == 1 {
			return nil
		}
	}
	return errors.New("key allocation failed")
}

func purchase(ctx context.Context, pool *pgxpool.Pool, buyer int64, r Request, generate func() string) (Order, error) {
	var order Order
	if err := r.validate(); err != nil {
		return order, err
	}
	err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Serialize checkouts for this buyer. The next statement sees the previous commit.
		var id int64
		if err := tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", buyer).Scan(&id); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, "SELECT id FROM orders WHERE user_id=$1 AND checkout_id=$2", buyer, r.Checkout).Scan(&id)
		if err == nil {
			list, err := history(ctx, tx, buyer, id)
			if err != nil {
				return err
			}
			if len(list) != 1 || !r.matches(list[0]) {
				return conflict
			}
			order = list[0]
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		order, err = quote(ctx, tx, r)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO orders(user_id,checkout_id,total_cents) VALUES($1,$2,$3)
 RETURNING id,purchased_at`, buyer, r.Checkout, order.Total).Scan(&order.ID, &order.Date)
		if err != nil {
			return err
		}
		for i := range order.Items {
			if err := insertItem(ctx, tx, order.ID, &order.Items[i], generate); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return order, nil
}
