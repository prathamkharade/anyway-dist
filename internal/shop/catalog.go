// Package shop is the storefront: catalogue (brands, categories, subcategories,
// products + admin-only inventory), cart, order requests, callback requests,
// site settings, the public pages and the admin panel.
package shop

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"app/internal/listing"
	"app/internal/seo"
)

// Term is a brand, category or subcategory (name + photo).
type Term struct {
	ID         string
	CategoryID string // subcategories only
	Name       string
	NameHI     string
	NameMR     string
	PhotoID    *string
	Products   int
}

// Taxonomy tables (whitelist – these strings reach SQL).
const (
	Brands        = "brands"
	Categories    = "categories"
	Subcategories = "subcategories"
)

func validTable(t string) bool { return t == Brands || t == Categories || t == Subcategories }

// fk is the products column that references the table.
func fk(table string) string {
	switch table {
	case Brands:
		return "brand_id"
	case Categories:
		return "category_id"
	default:
		return "subcategory_id"
	}
}

type Product struct {
	ID            string
	BrandID       string
	CategoryID    string
	SubcategoryID string
	Name          string
	Price         int64
	Original      *int64
	Unit          int
	Description   string
	Photos        []string
	Active        bool
	StockStatus   string
	StockQty      int
	StockNote     string
	Views         int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Card is the product-list view: first photo, name, price.
type Card struct {
	ID       string
	Name     string
	Price    int64
	Original *int64
	Unit     int
	Photo    *string
}

// AdminRow is the admin product/inventory list view.
type AdminRow struct {
	ID          string
	Name        string
	Price       int64
	Photo       *string
	Active      bool
	StockStatus string
	StockQty    int
	StockNote   string
	Ordered     int // units in open orders
	Brand       string
	Category    string
	Views       int
}

var StockStatuses = []string{"in_stock", "low", "out_of_stock", "on_order"}

// PublicSpec: what visitors can search, filter and sort.
var PublicSpec = listing.Spec{
	From:       "products",
	Select:     "id, name, price_paise, original_paise, unit, photos[1]",
	SearchFTS:  "search",
	SearchLike: []string{"name"},
	Filters: []listing.Filter{
		{Param: "brand", Column: "brand_id", Op: listing.In, Kind: listing.String, Label: "Brand"},
		{Param: "cat", Column: "category_id", Op: listing.Eq, Kind: listing.String, Label: "Category"},
		{Param: "sub", Column: "subcategory_id", Op: listing.Eq, Kind: listing.String, Label: "Type"},
	},
	Sorts: map[string]string{
		"new":  "created_at DESC, id DESC",
		"low":  "price_paise ASC, id ASC",
		"high": "price_paise DESC, id DESC",
		"pop":  "views DESC, id DESC",
	},
	DefaultSort:    "pop",
	DefaultPerPage: 24,
	MaxPerPage:     48,
}

// AdminSpec: admin product + inventory list.
var AdminSpec = listing.Spec{
	From: "products p JOIN brands b ON b.id = p.brand_id JOIN categories c ON c.id = p.category_id",
	Select: `p.id, p.name, p.price_paise, p.photos[1], p.active, p.stock_status, p.stock_qty, p.stock_note,
		(SELECT COALESCE(sum(oi.qty), 0)::int FROM order_items oi JOIN orders o ON o.id = oi.order_id
		 WHERE oi.product_id = p.id AND o.status IN ('new', 'called', 'confirmed')), b.name, c.name, p.views`,
	SearchFTS:  "p.search",
	SearchLike: []string{"p.name"},
	Filters: []listing.Filter{
		{Param: "stock", Column: "p.stock_status", Op: listing.In, Kind: listing.Enum, Values: StockStatuses, Label: "Stock"},
		{Param: "brand", Column: "p.brand_id", Op: listing.Eq, Kind: listing.String, Label: "Brand"},
		{Param: "cat", Column: "p.category_id", Op: listing.Eq, Kind: listing.String, Label: "Category"},
		{Param: "active", Column: "p.active", Op: listing.Eq, Kind: listing.Bool, Label: "Visible"},
	},
	Sorts: map[string]string{
		"updated": "p.updated_at DESC, p.id DESC",
		"name":    "p.name ASC, p.id ASC",
		"stock":   "p.stock_qty ASC, p.id ASC",
		"views":   "p.views DESC, p.id DESC",
	},
	DefaultSort:    "updated",
	DefaultPerPage: 30,
}

type Repo struct{ pool *pgxpool.Pool }

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

// --- taxonomy ------------------------------------------------------------------------

func (r *Repo) Terms(ctx context.Context, table string) ([]Term, error) {
	if !validTable(table) {
		return nil, errors.New("shop: bad table")
	}
	cat := "''"
	if table == Subcategories {
		cat = "t.category_id::text"
	}
	rows, err := r.pool.Query(ctx, `SELECT t.id, `+cat+`, t.name, t.name_hi, t.name_mr, t.photo_id,
		(SELECT count(*) FROM products p WHERE p.`+fk(table)+` = t.id)::int
		FROM `+table+` t ORDER BY lower(t.name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Term])
}

func (r *Repo) Term(ctx context.Context, table, id string) (*Term, error) {
	ts, err := r.Terms(ctx, table) // tables are small (hundreds of rows at most)
	if err != nil {
		return nil, err
	}
	for i := range ts {
		if ts[i].ID == id {
			return &ts[i], nil
		}
	}
	return nil, pgx.ErrNoRows
}

func (r *Repo) SaveTerm(ctx context.Context, table string, t *Term) error {
	if !validTable(table) {
		return errors.New("shop: bad table")
	}
	if t.ID == "" {
		if table == Subcategories {
			return r.pool.QueryRow(ctx, `INSERT INTO subcategories (category_id, name, name_hi, name_mr, photo_id)
				VALUES ($1, $2, $3, $4, $5) RETURNING id`, t.CategoryID, t.Name, t.NameHI, t.NameMR, t.PhotoID).Scan(&t.ID)
		}
		return r.pool.QueryRow(ctx, `INSERT INTO `+table+` (name, name_hi, name_mr, photo_id) VALUES ($1, $2, $3, $4) RETURNING id`,
			t.Name, t.NameHI, t.NameMR, t.PhotoID).Scan(&t.ID)
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE `+table+` SET name = $2, name_hi = $3, name_mr = $4, photo_id = $5 WHERE id = $1`,
			t.ID, t.Name, t.NameHI, t.NameMR, t.PhotoID)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		if err != nil || table != Subcategories {
			return err
		}
		// moving a subcategory to another category moves its products too
		if _, err := tx.Exec(ctx, "UPDATE subcategories SET category_id = $2 WHERE id = $1", t.ID, t.CategoryID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE products SET category_id = $2, updated_at = now() WHERE subcategory_id = $1", t.ID, t.CategoryID)
		return err
	})
}

// DeleteTerm moves affected products to the replacement(s) first, then deletes.
// brands: replace = brand id. categories: replace = category id, replaceSub = one of its subcategories.
// subcategories: replace = subcategory id (products also take its category).
func (r *Repo) DeleteTerm(ctx context.Context, table, id, replace, replaceSub string) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM products WHERE "+fk(table)+" = $1", id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			if replace == "" || replace == id {
				return ErrNeedReplacement
			}
			var err error
			switch table {
			case Brands:
				_, err = tx.Exec(ctx, "UPDATE products SET brand_id = $2, updated_at = now() WHERE brand_id = $1", id, replace)
			case Categories:
				var ok bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM subcategories WHERE id = $1 AND category_id = $2)",
					replaceSub, replace).Scan(&ok); err != nil || !ok {
					return ErrNeedReplacement
				}
				_, err = tx.Exec(ctx, "UPDATE products SET category_id = $2, subcategory_id = $3, updated_at = now() WHERE category_id = $1",
					id, replace, replaceSub)
			case Subcategories:
				_, err = tx.Exec(ctx, `UPDATE products SET subcategory_id = $2, updated_at = now(),
					category_id = (SELECT category_id FROM subcategories WHERE id = $2) WHERE subcategory_id = $1`, id, replace)
			}
			if err != nil {
				return err
			}
		}
		if table == Categories {
			if _, err := tx.Exec(ctx, "DELETE FROM subcategories WHERE category_id = $1", id); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM "+table+" WHERE id = $1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

var ErrNeedReplacement = errors.New("shop: choose a replacement first")

// FacetBrands lists brands that have active products matching scope (e.g. one subcategory).
func (r *Repo) FacetBrands(ctx context.Context, col, id string) ([]Term, error) {
	if col != "subcategory_id" && col != "category_id" {
		return nil, errors.New("shop: bad facet")
	}
	rows, err := r.pool.Query(ctx, `SELECT b.id, '', b.name, b.name_hi, b.name_mr, b.photo_id, count(p.id)::int
		FROM brands b JOIN products p ON p.brand_id = b.id
		WHERE p.active AND p.`+col+` = $1 GROUP BY b.id ORDER BY lower(b.name)`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Term])
}

// --- products ------------------------------------------------------------------------

const productCols = `id, brand_id, category_id, subcategory_id, name, price_paise, original_paise, unit, description,
	photos::text[], active, stock_status, stock_qty, stock_note, views, created_at, updated_at`

func (r *Repo) Product(ctx context.Context, id string) (*Product, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+productCols+" FROM products WHERE id = $1", id)
	if err != nil {
		return nil, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Product])
	return &p, err
}

func (r *Repo) SaveProduct(ctx context.Context, p *Product) error {
	if p.ID == "" {
		return r.pool.QueryRow(ctx, `INSERT INTO products (brand_id, category_id, subcategory_id, name, price_paise, original_paise,
			unit, description, photos, active, stock_status, stock_qty, stock_note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::uuid[], $10, $11, $12, $13) RETURNING id`,
			p.BrandID, p.CategoryID, p.SubcategoryID, p.Name, p.Price, p.Original, p.Unit, p.Description, p.Photos, p.Active,
			p.StockStatus, p.StockQty, p.StockNote).Scan(&p.ID)
	}
	tag, err := r.pool.Exec(ctx, `UPDATE products SET brand_id = $2, category_id = $3, subcategory_id = $4, name = $5,
		price_paise = $6, original_paise = $7, unit = $8, description = $9, photos = $10::uuid[], active = $11,
		stock_status = $12, stock_qty = $13, stock_note = $14, updated_at = now() WHERE id = $1`,
		p.ID, p.BrandID, p.CategoryID, p.SubcategoryID, p.Name, p.Price, p.Original, p.Unit, p.Description, p.Photos, p.Active,
		p.StockStatus, p.StockQty, p.StockNote)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (r *Repo) DeleteProduct(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM products WHERE id = $1", id)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (r *Repo) UpdateStock(ctx context.Context, id, status string, qty int, note string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE products SET stock_status = $2, stock_qty = $3, stock_note = $4, updated_at = now()
		WHERE id = $1`, id, status, qty, note)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

func (r *Repo) SetActive(ctx context.Context, id string, active bool) error {
	_, err := r.pool.Exec(ctx, "UPDATE products SET active = $2, updated_at = now() WHERE id = $1", id, active)
	return err
}

// CountBy counts products referencing a taxonomy term (for "N products will be affected").
func (r *Repo) CountBy(ctx context.Context, table, id string) (int, error) {
	if !validTable(table) {
		return 0, errors.New("shop: bad table")
	}
	var n int
	err := r.pool.QueryRow(ctx, "SELECT count(*) FROM products WHERE "+fk(table)+" = $1", id).Scan(&n)
	return n, err
}

func (r *Repo) Viewed(ctx context.Context, id string) {
	_, _ = r.pool.Exec(ctx, "UPDATE products SET views = views + 1 WHERE id = $1", id)
}

// Cards lists public products. scope is extra trusted SQL using $1.. (e.g. "brand_id = $1").
func (r *Repo) Cards(ctx context.Context, p listing.Params, scope string, args ...any) (listing.Page[Card], error) {
	where := "active"
	if scope != "" {
		where += " AND " + scope
	}
	q, a, cq, ca := PublicSpec.Build(p, where, args...)
	rows, err := r.pool.Query(ctx, q, a...)
	if err != nil {
		return listing.Page[Card]{}, err
	}
	cards, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Card])
	if err != nil {
		return listing.Page[Card]{}, err
	}
	total := -1
	if err := r.pool.QueryRow(ctx, cq, ca...).Scan(&total); err != nil {
		return listing.Page[Card]{}, err
	}
	return listing.NewPage(cards, p, total, PublicSpec.CountLimit), nil
}

// CardsByIDs loads cards for the cart (any order).
func (r *Repo) CardsByIDs(ctx context.Context, ids []string) (map[string]Card, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+PublicSpec.Select+" FROM products WHERE active AND id = ANY($1::uuid[])", ids)
	if err != nil {
		return nil, err
	}
	cards, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Card])
	if err != nil {
		return nil, err
	}
	out := map[string]Card{}
	for _, c := range cards {
		out[c.ID] = c
	}
	return out, nil
}

// Related returns other active products of the same subcategory.
func (r *Repo) Related(ctx context.Context, p *Product, n int) ([]Card, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+PublicSpec.Select+` FROM products
		WHERE active AND subcategory_id = $1 AND id <> $2 ORDER BY views DESC, id LIMIT $3`, p.SubcategoryID, p.ID, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Card])
}

func (r *Repo) Popular(ctx context.Context, n int) ([]Card, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+PublicSpec.Select+" FROM products WHERE active ORDER BY views DESC, created_at DESC LIMIT $1", n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Card])
}

func (r *Repo) AdminList(ctx context.Context, p listing.Params) (listing.Page[AdminRow], error) {
	q, a, cq, ca := AdminSpec.Build(p, "")
	rows, err := r.pool.Query(ctx, q, a...)
	if err != nil {
		return listing.Page[AdminRow]{}, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AdminRow])
	if err != nil {
		return listing.Page[AdminRow]{}, err
	}
	total := -1
	if err := r.pool.QueryRow(ctx, cq, ca...).Scan(&total); err != nil {
		return listing.Page[AdminRow]{}, err
	}
	return listing.NewPage(list, p, total, AdminSpec.CountLimit), nil
}

// StockSummary counts products per stock status (admin dashboard).
func (r *Repo) StockSummary(ctx context.Context) (map[string]int, error) {
	rows, err := r.pool.Query(ctx, "SELECT stock_status, count(*)::int FROM products GROUP BY stock_status")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}

// Sitemap lists public catalogue URLs.
func (r *Repo) Sitemap(ctx context.Context) ([]seo.URL, error) {
	rows, err := r.pool.Query(ctx, `SELECT '/p/' || id, updated_at FROM products WHERE active
		UNION ALL SELECT '/brand/' || id, created_at FROM brands
		UNION ALL SELECT '/categories/' || id, created_at FROM categories
		UNION ALL SELECT '/sub/' || id, created_at FROM subcategories LIMIT 45000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (seo.URL, error) {
		var u seo.URL
		err := row.Scan(&u.Loc, &u.Changed)
		return u, err
	})
}
