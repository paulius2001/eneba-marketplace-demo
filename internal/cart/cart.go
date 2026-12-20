package cart

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"strconv"
	"strings"
)

const MaxItems = 120

func Parse(raw string) ([]int64, error) {
	ids := []int64{}
	if raw == "" {
		return ids, nil
	}
	seen := map[int64]bool{}
	for _, part := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(part, 10, 54)
		if err != nil || id <= 0 || seen[id] || len(ids) >= MaxItems || strconv.FormatInt(id, 10) != part {
			return nil, errors.New("Invalid or duplicate offer ID")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

type Item struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
	Seller    string `json:"seller"`
	Available bool   `json:"available"`
	Price     int64  `json:"price"`
}
type Quote struct {
	Items []Item `json:"items"`
	Total int64  `json:"total"`
}
type Queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func Resolve(ctx context.Context, db Queryer, ids []int64) (Quote, error) {
	var q Quote
	rows, err := db.Query(ctx, `SELECT x.id,coalesce(p.title,''),coalesce(p.slug,''),coalesce(s.name,''),
 coalesce(o.active,false),CASE WHEN o.active THEN o.price_cents ELSE 0 END
 FROM unnest($1::bigint[]) WITH ORDINALITY AS x(id,position)
 LEFT JOIN offers o ON o.id=x.id LEFT JOIN products p ON p.id=o.product_id
 LEFT JOIN sellers s ON s.id=o.seller_id ORDER BY x.position`, ids)
	if err != nil {
		return q, err
	}
	q.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Item])
	for _, i := range q.Items {
		if i.Available {
			q.Total += i.Price
		}
	}
	return q, err
}
