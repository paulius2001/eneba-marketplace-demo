package catalog

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Product struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Platform    string `json:"platform"`
	Region      string `json:"region"`
	Description string `json:"description"`
	Price       int    `json:"price"`
}

const columns = `SELECT c.slug,c.title,c.platform,c.region,c.description,c.from_price_cents FROM catalog c `

func products(ctx context.Context, p *pgxpool.Pool, clause string, args ...any) ([]Product, error) {
	rows, err := p.Query(ctx, columns+clause, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
}

var ErrFilter = errors.New("Check the search, filters and price range")
var sorts = map[string]string{
	"":      "priority, score DESC, title",
	"price": "from_price_cents, title",
	"high":  "from_price_cents DESC, title",
	"title": "title",
}

func price(s string, fallback int) (int, error) {
	if s == "" {
		return fallback, nil
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 || whole == "" || strings.Trim(whole+frac, "0123456789") != "" {
		return 0, ErrFilter
	}
	n, err := strconv.ParseInt(whole+(frac + "00")[:2], 10, 32)
	if err != nil {
		return 0, ErrFilter
	}
	return int(n), nil
}

type Results struct {
	Items     []Product `json:"items"`
	Platforms []string  `json:"platforms"`
	Regions   []string  `json:"regions"`
}

func validText(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func Search(ctx context.Context, p *pgxpool.Pool, v url.Values) (Results, error) {
	var result Results
	low, e1 := price(v.Get("min"), 0)
	high, e2 := price(v.Get("max"), 2147483647)
	order, ok := sorts[v.Get("sort")]
	q := strings.TrimSpace(v.Get("q"))
	if !ok || e1 != nil || e2 != nil || low > high || !validText(q, 200) || !validText(v.Get("platform"), 100) || !validText(v.Get("region"), 100) {
		return result, ErrFilter
	}
	var limit any // NULL means no limit for the full store.
	if v.Get("suggest") == "1" {
		limit = 5
	}
	// Only allowlisted ordering is interpolated. Position treats % and _ literally.
	rows, err := p.Query(ctx, `WITH ranked AS (
 SELECT slug,title,platform,region,description,from_price_cents,
 CASE WHEN $1='' THEN 0 WHEN lower(title)=lower($1) THEN 1
 WHEN starts_with(lower(title),lower($1)) THEN 2
 WHEN strpos(lower(title),lower($1))>0 THEN 3 ELSE 4 END AS priority,
 CASE WHEN length($1)>=3 THEN word_similarity(lower($1),lower(title)) ELSE 0 END AS score
 FROM catalog WHERE ($2='' OR platform=$2) AND ($3='' OR region=$3)
 AND from_price_cents BETWEEN $4 AND $5)
 SELECT slug,title,platform,region,description,from_price_cents FROM ranked
 WHERE priority<4 OR score>=0.35 ORDER BY `+order+`,slug LIMIT $6`, q, v.Get("platform"), v.Get("region"), low, high, limit)
	if err != nil {
		return result, err
	}
	result.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
	if err == nil && limit == nil {
		err = p.QueryRow(ctx, `SELECT ARRAY(SELECT DISTINCT platform FROM catalog ORDER BY platform),
 ARRAY(SELECT DISTINCT region FROM catalog ORDER BY region)`).Scan(&result.Platforms, &result.Regions)
	}
	return result, err
}

type Offer struct {
	ID     int64  `json:"id"`
	Seller string `json:"seller"`
	Price  int    `json:"price"`
}
type Detail struct {
	Product
	Offers []Offer `json:"offers"`
}

func Get(ctx context.Context, p *pgxpool.Pool, slug string) (Detail, error) {
	var d Detail
	// One statement keeps product and comparison prices on the same snapshot.
	rows, err := p.Query(ctx, `SELECT c.slug,c.title,c.platform,c.region,c.description,c.from_price_cents,
 o.id,s.name,o.price_cents FROM catalog c JOIN offers o ON o.product_id=c.id AND o.active
 JOIN sellers s ON s.id=o.seller_id WHERE c.slug=$1 ORDER BY o.price_cents,s.name`, slug)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var o Offer
		if err := rows.Scan(&d.Slug, &d.Title, &d.Platform, &d.Region, &d.Description, &d.Price, &o.ID, &o.Seller, &o.Price); err != nil {
			return d, err
		}
		d.Offers = append(d.Offers, o)
	}
	if rows.Err() != nil {
		return d, rows.Err()
	}
	if len(d.Offers) == 0 {
		return d, pgx.ErrNoRows
	}
	return d, nil
}

type Block struct {
	Code        string     `json:"code"`
	Kind        string     `json:"kind"`
	Heading     string     `json:"heading"`
	Body        string     `json:"body"`
	Destination string     `json:"destination"`
	Ends        *time.Time `json:"ends"`
	ExpiresIn   int64      `json:"expiresIn"`
	Items       []Product  `json:"items"`
}

func Home(ctx context.Context, p *pgxpool.Pool) ([]Block, error) {
	rows, err := p.Query(ctx, `SELECT code,kind,heading,coalesce(body,''),coalesce(destination,'/store'),ends_at
 FROM home_blocks WHERE (starts_at IS NULL OR starts_at<=now()) AND (ends_at IS NULL OR ends_at>now())
 ORDER BY position,code`)
	if err != nil {
		return nil, err
	}
	blocks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Block, error) {
		var b Block
		err := row.Scan(&b.Code, &b.Kind, &b.Heading, &b.Body, &b.Destination, &b.Ends)
		return b, err
	})
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		b := &blocks[i]
		if b.Ends != nil {
			b.ExpiresIn = time.Until(*b.Ends).Milliseconds()
		}
		switch b.Kind {
		case "featured":
			b.Items, err = products(ctx, p, `JOIN home_block_products h ON h.product_id=c.id WHERE h.block_code=$1 ORDER BY h.position`, b.Code)
		case "best_sellers":
			b.Items, err = products(ctx, p, `JOIN (SELECT o.product_id,count(*) AS sold FROM order_items i
 JOIN orders r ON r.id=i.order_id JOIN offers o ON o.id=i.offer_id GROUP BY o.product_id) sales
 ON sales.product_id=c.id ORDER BY sold DESC,c.title,c.slug LIMIT 4`)
			if err == nil && len(b.Items) == 0 {
				b.Heading = "Lowest starting prices"
				b.Body = "No best sellers yet. These games have the lowest current prices."
				b.Items, err = products(ctx, p, "ORDER BY c.from_price_cents,c.slug LIMIT 4")
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return blocks, nil
}
