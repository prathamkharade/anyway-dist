package shop

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"app/internal/listing"
	"app/internal/privacy"
	"app/internal/security"
)

var OrderStatuses = []string{"new", "called", "confirmed", "dispatched", "delivered", "cancelled"}

type Order struct {
	ID        string
	OwnerID   string
	Status    string
	Name      string
	Address   string
	Note      string
	AdminNote string
	Phone     string // customer's login phone (admin views)
	Total     int64
	CreatedAt time.Time
	UpdatedAt time.Time
	Items     []OrderItem
}

type OrderItem struct {
	ProductID *string
	Name      string
	Price     int64
	Unit      int
	Qty       int
}

func (i OrderItem) Line() int64 { return i.Price * int64(i.Qty) }

type Callback struct {
	ID            string
	Name          string
	Phone         string
	Topic         string
	PreferredTime string
	ProductID     *string
	ProductName   string
	Status        string
	CreatedAt     time.Time
}

var (
	Topics = []string{"price", "fit", "subsidy", "repair", "other"}
	Times  = []string{"now", "morning", "afternoon", "evening"}
)

// OrderSpec: admin order list (filters only on non-personal columns; names are encrypted).
var OrderSpec = listing.Spec{
	From:   "orders o JOIN users u ON u.id = o.owner_id",
	Select: "o.id, o.owner_id, o.status, o.name_enc, o.address_enc, o.note_enc, o.admin_note_enc, u.phone_enc, o.total_paise, o.created_at, o.updated_at",
	Filters: []listing.Filter{
		{Param: "status", Column: "o.status", Op: listing.In, Kind: listing.Enum, Values: OrderStatuses, Label: "Status"},
		{Param: "from", Column: "o.created_at", Op: listing.Gte, Kind: listing.Date, Label: "From"},
		{Param: "to", Column: "o.created_at", Op: listing.Lte, Kind: listing.Date, Label: "To"},
	},
	Sorts:          map[string]string{"newest": "o.created_at DESC, o.id DESC", "oldest": "o.created_at ASC, o.id ASC"},
	DefaultSort:    "newest",
	DefaultPerPage: 30,
}

type Orders struct {
	pool *pgxpool.Pool
	keys *security.Keyring
}

func NewOrders(pool *pgxpool.Pool, keys *security.Keyring) *Orders {
	o := &Orders{pool: pool, keys: keys}
	// Data-subject access (DPDP s.11 / GDPR Art. 15): everything stored about a customer.
	privacy.RegisterExporter("orders", func(ctx context.Context, userID string) (any, error) {
		return o.ByOwner(ctx, userID)
	})
	privacy.RegisterExporter("callbacks", func(ctx context.Context, userID string) (any, error) {
		rows, err := pool.Query(ctx, cbSelect+" WHERE c.owner_id = $1 ORDER BY c.created_at", userID)
		if err != nil {
			return nil, err
		}
		return o.collectCallbacks(rows)
	})
	return o
}

func (o *Orders) enc(v, aad string) ([]byte, error) {
	if v == "" {
		return nil, nil
	}
	return o.keys.Encrypt(v, aad)
}

// Create stores an order request with snapshot prices.
func (o *Orders) Create(ctx context.Context, ord *Order) error {
	name, err := o.keys.Encrypt(ord.Name, "orders.name")
	if err != nil {
		return err
	}
	addr, err := o.keys.Encrypt(ord.Address, "orders.address")
	if err != nil {
		return err
	}
	note, err := o.enc(ord.Note, "orders.note")
	if err != nil {
		return err
	}
	ord.Total = 0
	for _, it := range ord.Items {
		ord.Total += it.Line()
	}
	return pgx.BeginFunc(ctx, o.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO orders (owner_id, name_enc, address_enc, note_enc, total_paise)
			VALUES ($1, $2, $3, $4, $5) RETURNING id, status, created_at`, ord.OwnerID, name, addr, note, ord.Total).
			Scan(&ord.ID, &ord.Status, &ord.CreatedAt); err != nil {
			return err
		}
		for _, it := range ord.Items {
			if _, err := tx.Exec(ctx, `INSERT INTO order_items (order_id, product_id, name, price_paise, unit, qty)
				VALUES ($1, $2, $3, $4, $5, $6)`, ord.ID, it.ProductID, it.Name, it.Price, it.Unit, it.Qty); err != nil {
				return err
			}
		}
		return nil
	})
}

func (o *Orders) scan(row pgx.Row) (*Order, error) {
	var ord Order
	var name, addr, note, anote, phone []byte
	if err := row.Scan(&ord.ID, &ord.OwnerID, &ord.Status, &name, &addr, &note, &anote, &phone, &ord.Total,
		&ord.CreatedAt, &ord.UpdatedAt); err != nil {
		return nil, err
	}
	ord.Name = o.keys.MustDecrypt(name, "orders.name")
	ord.Address = o.keys.MustDecrypt(addr, "orders.address")
	ord.Note = o.keys.MustDecrypt(note, "orders.note")
	ord.AdminNote = o.keys.MustDecrypt(anote, "orders.admin_note")
	ord.Phone = o.keys.MustDecrypt(phone, "users.phone")
	return &ord, nil
}

func (o *Orders) loadItems(ctx context.Context, list []*Order) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, len(list))
	byID := map[string]*Order{}
	for i, ord := range list {
		ids[i] = ord.ID
		byID[ord.ID] = ord
	}
	rows, err := o.pool.Query(ctx, `SELECT order_id, product_id::text, name, price_paise, unit, qty FROM order_items
		WHERE order_id = ANY($1::uuid[]) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var oid string
		var it OrderItem
		if err := rows.Scan(&oid, &it.ProductID, &it.Name, &it.Price, &it.Unit, &it.Qty); err != nil {
			return err
		}
		byID[oid].Items = append(byID[oid].Items, it)
	}
	return rows.Err()
}

func (o *Orders) query(ctx context.Context, sql string, args ...any) ([]*Order, error) {
	rows, err := o.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Order
	for rows.Next() {
		ord, err := o.scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ord)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, o.loadItems(ctx, out)
}

// ByOwner lists a customer's own orders.
func (o *Orders) ByOwner(ctx context.Context, ownerID string) ([]*Order, error) {
	return o.query(ctx, "SELECT "+OrderSpec.Select+" FROM "+OrderSpec.From+" WHERE o.owner_id = $1 ORDER BY o.created_at DESC LIMIT 200", ownerID)
}

// Get loads one order. ownerID "" = admin (any order); otherwise scoped (IDOR-safe).
func (o *Orders) Get(ctx context.Context, id, ownerID string) (*Order, error) {
	list, err := o.query(ctx, "SELECT "+OrderSpec.Select+" FROM "+OrderSpec.From+
		" WHERE o.id = $1 AND ($2 = '' OR o.owner_id::text = $2)", id, ownerID)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, pgx.ErrNoRows
	}
	return list[0], nil
}

func (o *Orders) AdminList(ctx context.Context, p listing.Params) (listing.Page[*Order], error) {
	q, a, cq, ca := OrderSpec.Build(p, "")
	list, err := o.query(ctx, q, a...)
	if err != nil {
		return listing.Page[*Order]{}, err
	}
	total := -1
	if err := o.pool.QueryRow(ctx, cq, ca...).Scan(&total); err != nil {
		return listing.Page[*Order]{}, err
	}
	return listing.NewPage(list, p, total, 0), nil
}

func (o *Orders) Update(ctx context.Context, id, status, adminNote string) error {
	n, err := o.enc(adminNote, "orders.admin_note")
	if err != nil {
		return err
	}
	tag, err := o.pool.Exec(ctx, "UPDATE orders SET status = $2, admin_note_enc = $3, updated_at = now() WHERE id = $1", id, status, n)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// Counts returns order counts per status (admin dashboard).
func (o *Orders) Counts(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	rows, err := o.pool.Query(ctx, `SELECT status, count(*)::int FROM orders GROUP BY status
		UNION ALL SELECT 'callbacks', count(*)::int FROM callbacks WHERE status = 'new'
		UNION ALL SELECT 'customers', count(*)::int FROM users WHERE role = 'user'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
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

// --- callbacks -----------------------------------------------------------------------

const cbSelect = `SELECT c.id, c.name_enc, c.phone_enc, c.topic, c.preferred_time, c.product_id::text, COALESCE(p.name, ''),
	c.status, c.created_at FROM callbacks c LEFT JOIN products p ON p.id = c.product_id`

func (o *Orders) AddCallback(ctx context.Context, ownerID string, cb *Callback) error {
	name, err := o.keys.Encrypt(cb.Name, "callbacks.name")
	if err != nil {
		return err
	}
	phone, err := o.keys.Encrypt(cb.Phone, "callbacks.phone")
	if err != nil {
		return err
	}
	var owner any
	if ownerID != "" {
		owner = ownerID
	}
	return o.pool.QueryRow(ctx, `INSERT INTO callbacks (owner_id, name_enc, phone_enc, topic, preferred_time, product_id)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`, owner, name, phone, cb.Topic, cb.PreferredTime, cb.ProductID).Scan(&cb.ID)
}

func (o *Orders) collectCallbacks(rows pgx.Rows) ([]Callback, error) {
	defer rows.Close()
	var out []Callback
	for rows.Next() {
		var c Callback
		var name, phone []byte
		if err := rows.Scan(&c.ID, &name, &phone, &c.Topic, &c.PreferredTime, &c.ProductID, &c.ProductName, &c.Status, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Name = o.keys.MustDecrypt(name, "callbacks.name")
		c.Phone = o.keys.MustDecrypt(phone, "callbacks.phone")
		out = append(out, c)
	}
	return out, rows.Err()
}

// Callbacks lists callback requests; status "" = all.
func (o *Orders) Callbacks(ctx context.Context, status string) ([]Callback, error) {
	rows, err := o.pool.Query(ctx, cbSelect+" WHERE ($1 = '' OR c.status = $1) ORDER BY c.status = 'new' DESC, c.created_at DESC LIMIT 300", status)
	if err != nil {
		return nil, err
	}
	return o.collectCallbacks(rows)
}

func (o *Orders) SetCallbackStatus(ctx context.Context, id, status string) error {
	tag, err := o.pool.Exec(ctx, "UPDATE callbacks SET status = $2 WHERE id = $1", id, status)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// Retention deletes callback requests older than 180 days (data map: legitimate use, short retention).
func (o *Orders) Retention(ctx context.Context) error {
	_, err := o.pool.Exec(ctx, "DELETE FROM callbacks WHERE created_at < now() - interval '180 days'")
	return err
}

// Customer is the admin's customer list row.
type Customer struct {
	ID        string
	Name      string
	Phone     string
	Address   string
	Orders    int
	Spent     int64
	CreatedAt time.Time
	LastLogin *time.Time
}

func (o *Orders) Customers(ctx context.Context) ([]Customer, error) {
	rows, err := o.pool.Query(ctx, `SELECT u.id, u.name_enc, u.phone_enc, u.address_enc,
		(SELECT count(*)::int FROM orders WHERE owner_id = u.id),
		(SELECT COALESCE(sum(total_paise), 0)::bigint FROM orders WHERE owner_id = u.id AND status <> 'cancelled'),
		u.created_at, u.last_login_at
		FROM users u WHERE u.role = 'user' ORDER BY u.created_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Customer
	for rows.Next() {
		var c Customer
		var name, phone, addr []byte
		if err := rows.Scan(&c.ID, &name, &phone, &addr, &c.Orders, &c.Spent, &c.CreatedAt, &c.LastLogin); err != nil {
			return nil, err
		}
		c.Name = o.keys.MustDecrypt(name, "users.name")
		c.Phone = o.keys.MustDecrypt(phone, "users.phone")
		c.Address = o.keys.MustDecrypt(addr, "users.address")
		out = append(out, c)
	}
	return out, rows.Err()
}
