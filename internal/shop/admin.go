package shop

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"app/internal/audit"
	"app/internal/database"
	"app/internal/httpx"
	"app/internal/listing"
	"app/internal/media"
	"app/internal/seo"
	"app/internal/validate"
)

// adminOnly sends anyone who is not an admin to the admin login (404 would hide the panel,
// but the owner needs a simple bookmarkable URL; the login reveals nothing).
func adminOnly(c fiber.Ctx) error {
	if c.Path() == "/admin/login" {
		return c.Next()
	}
	if !httpx.User(c).IsAdmin() {
		return httpx.Redirect(c, "/admin/login?next="+url.QueryEscape(c.OriginalURL()))
	}
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	httpx.SetMeta(c, seo.Meta{Title: "Admin", NoIndex: true})
	return c.Next()
}

func (m *Module) adminRoutes(app fiber.Router) {
	a := app.Group("/admin", adminOnly)
	a.Get("/", m.dashboard)

	a.Get("/products", m.adminProducts)
	a.Get("/products/new", m.productForm)
	a.Post("/products", m.productSave)
	a.Get("/products/:id", m.productForm)
	a.Post("/products/:id", m.productSave)
	a.Post("/products/:id/delete", m.productDelete)
	a.Post("/products/:id/stock", m.productStock)

	a.Get("/t/:table", m.terms)
	a.Get("/t/:table/new", m.termForm)
	a.Post("/t/:table", m.termSave)
	a.Get("/t/:table/:id", m.termForm)
	a.Post("/t/:table/:id", m.termSave)
	a.Get("/t/:table/:id/delete", m.termDeletePage)
	a.Post("/t/:table/:id/delete", m.termDelete)

	a.Get("/orders", m.adminOrders)
	a.Get("/orders/:id", m.adminOrder)
	a.Post("/orders/:id", m.adminOrderUpdate)
	a.Get("/callbacks", m.adminCallbacks)
	a.Post("/callbacks/:id", m.adminCallbackDone)
	a.Get("/customers", m.adminCustomers)
	a.Get("/settings", m.settingsPage)
	a.Post("/settings", m.settingsSave)
	a.Get("/poster", m.poster)
}

func idParam(c fiber.Ctx) (string, error) {
	id := c.Params("id")
	if !validate.IsUUID(id) {
		return "", fiber.ErrNotFound
	}
	return id, nil
}

func notFound(err error) error {
	if database.IsNotFound(err) {
		return fiber.ErrNotFound
	}
	return err
}

// --- dashboard -------------------------------------------------------------------------

type Dashboard struct {
	Orders    map[string]int
	Stock     map[string]int
	Recent    []*Order
	Callbacks []Callback
}

func (m *Module) dashboard(c fiber.Ctx) error {
	ctx := c.Context()
	var d Dashboard
	var err error
	if d.Orders, err = m.Orders.Counts(ctx); err != nil {
		return err
	}
	if d.Stock, err = m.Repo.StockSummary(ctx); err != nil {
		return err
	}
	page, err := m.Orders.AdminList(ctx, OrderSpec.Parse(url.Values{"status": {"new", "called"}, "per_page": {"8"}}))
	if err != nil {
		return err
	}
	d.Recent = page.Items
	if d.Callbacks, err = m.Orders.Callbacks(ctx, "new"); err != nil {
		return err
	}
	if len(d.Callbacks) > 8 {
		d.Callbacks = d.Callbacks[:8]
	}
	return httpx.Render(c, AdminDashboard(d))
}

// --- products ----------------------------------------------------------------------------

type AdminProductsView struct {
	Page   listing.Page[AdminRow]
	Pics   map[string]*media.Media
	Brands []Term
	Cats   []Term
}

func (m *Module) adminProducts(c fiber.Ctx) error {
	q := httpx.Query(c)
	for _, k := range []string{"brand", "cat"} {
		if v := q.Get(k); v != "" && !validate.IsUUID(v) {
			q.Del(k)
		}
	}
	page, err := m.Repo.AdminList(c.Context(), AdminSpec.Parse(q))
	if err != nil {
		return err
	}
	ids := make([]*string, len(page.Items))
	for i := range page.Items {
		ids[i] = page.Items[i].Photo
	}
	v := AdminProductsView{Page: page, Pics: m.pics(c, ids...)}
	if httpx.IsPartial(c) {
		return httpx.Render(c, AdminProductResults(v))
	}
	if v.Brands, err = m.Repo.Terms(c.Context(), Brands); err != nil {
		return err
	}
	if v.Cats, err = m.Repo.Terms(c.Context(), Categories); err != nil {
		return err
	}
	return httpx.Render(c, AdminProductsPage(v))
}

type ProductForm struct {
	ID                                 string
	BrandID, CategoryID, SubcategoryID string
	Name, Price, Original, Unit, Desc  string
	Photos                             []string
	Active                             bool
	StockStatus, StockQty, StockNote   string
	Brands, Cats, Subs                 []Term
	Pics                               map[string]*media.Media
	Errors                             validate.Errors
}

func (m *Module) loadTerms(c fiber.Ctx, f *ProductForm) error {
	var err error
	if f.Brands, err = m.Repo.Terms(c.Context(), Brands); err != nil {
		return err
	}
	if f.Cats, err = m.Repo.Terms(c.Context(), Categories); err != nil {
		return err
	}
	if f.Subs, err = m.Repo.Terms(c.Context(), Subcategories); err != nil {
		return err
	}
	ids := make([]*string, len(f.Photos))
	for i := range f.Photos {
		ids[i] = &f.Photos[i]
	}
	f.Pics = m.pics(c, ids...)
	if f.Errors == nil {
		f.Errors = validate.Errors{}
	}
	return nil
}

func (m *Module) productForm(c fiber.Ctx) error {
	f := ProductForm{Unit: "1", Active: true, StockStatus: "in_stock", StockQty: "0"}
	if c.Params("id") != "" {
		id, err := idParam(c)
		if err != nil {
			return err
		}
		p, err := m.Repo.Product(c.Context(), id)
		if err != nil {
			return notFound(err)
		}
		f = ProductForm{ID: p.ID, BrandID: p.BrandID, CategoryID: p.CategoryID, SubcategoryID: p.SubcategoryID, Name: p.Name,
			Price: RupeesInput(p.Price), Unit: strconv.Itoa(p.Unit), Desc: p.Description, Photos: p.Photos, Active: p.Active,
			StockStatus: p.StockStatus, StockQty: strconv.Itoa(p.StockQty), StockNote: p.StockNote}
		if p.Original != nil {
			f.Original = RupeesInput(*p.Original)
		}
	}
	if err := m.loadTerms(c, &f); err != nil {
		return err
	}
	return httpx.Render(c, AdminProductForm(f))
}

// uploadPhotos stores every file of a multipart field as public images (admin-owned media).
func (m *Module) uploadPhotos(c fiber.Ctx, field string, v *validate.V) []string {
	form, err := c.MultipartForm()
	if err != nil || form == nil {
		return nil
	}
	var ids []string
	for _, fh := range form.File[field] {
		if fh.Size == 0 {
			continue
		}
		f, err := fh.Open()
		if err != nil {
			v.Add(field, "Could not read "+fh.Filename)
			continue
		}
		md, err := m.Media.Upload(c.Context(), httpx.UserID(c), fh.Filename, f, "public")
		f.Close()
		switch {
		case errors.Is(err, media.ErrTooLarge):
			v.Add(field, fh.Filename+" is too large.")
		case err != nil:
			v.Add(field, fh.Filename+" could not be uploaded.")
		case md.Kind != media.Image:
			v.Add(field, fh.Filename+" is not an image.")
		default:
			ids = append(ids, md.ID)
		}
	}
	return ids
}

func (m *Module) productSave(c fiber.Ctx) error {
	ctx := c.Context()
	id := ""
	if c.Params("id") != "" {
		var err error
		if id, err = idParam(c); err != nil {
			return err
		}
	}
	f := ProductForm{ID: id, BrandID: c.FormValue("brand_id"), CategoryID: c.FormValue("category_id"),
		SubcategoryID: c.FormValue("subcategory_id"), Name: strings.TrimSpace(c.FormValue("name")),
		Price: c.FormValue("price"), Original: strings.TrimSpace(c.FormValue("original")), Unit: c.FormValue("unit", "1"),
		Desc: strings.TrimSpace(c.FormValue("description")), Active: c.FormValue("active") == "on",
		StockStatus: c.FormValue("stock_status", "in_stock"), StockQty: c.FormValue("stock_qty", "0"),
		StockNote: strings.TrimSpace(c.FormValue("stock_note"))}
	v := validate.New().Required("name", f.Name).MaxLen("name", f.Name, 300).MaxLen("description", f.Desc, 20000).
		OneOf("stock_status", f.StockStatus, StockStatuses...).MaxLen("stock_note", f.StockNote, 500)

	// kept photos (in submitted order), "cover" moves one to the front, then new uploads
	cover := c.FormValue("cover")
	var submitted []string
	if form, err := c.MultipartForm(); err == nil && form != nil {
		submitted = form.Value["photos"]
	} else {
		for _, b := range c.Request().PostArgs().PeekMulti("photos") {
			submitted = append(submitted, string(b))
		}
	}
	var kept []string
	for _, p := range submitted {
		if validate.IsUUID(p) && c.FormValue("remove_"+p) != "on" {
			kept = append(kept, p)
		}
	}
	for i, p := range kept {
		if p == cover && i > 0 {
			kept = append([]string{p}, append(kept[:i:i], kept[i+1:]...)...)
			break
		}
	}
	f.Photos = append(kept, m.uploadPhotos(c, "new_photos", v)...)
	if len(f.Photos) > 12 {
		v.Add("new_photos", "At most 12 photos per product.")
		f.Photos = f.Photos[:12]
	}

	price, ok := ParseINR(f.Price)
	v.Check(ok, "price", "Enter a price like 1250 or 1250.50.")
	var original *int64
	if f.Original != "" {
		o, ok := ParseINR(f.Original)
		v.Check(ok, "original", "Enter a valid amount or leave empty.")
		if ok {
			original = &o
		}
	}
	unit, err := strconv.Atoi(f.Unit)
	v.Check(err == nil && unit >= 1 && unit <= 100000, "unit", "Unit must be 1 or more.")
	qty, err := strconv.Atoi(f.StockQty)
	v.Check(err == nil && qty >= 0, "stock_qty", "Quantity must be 0 or more.")

	brand, err := m.Repo.Term(ctx, Brands, f.BrandID)
	v.Check(validate.IsUUID(f.BrandID) && err == nil && brand != nil, "brand_id", "Choose a brand.")
	_, err = m.Repo.Term(ctx, Categories, f.CategoryID)
	v.Check(validate.IsUUID(f.CategoryID) && err == nil, "category_id", "Choose a category.")
	sub, err := m.Repo.Term(ctx, Subcategories, f.SubcategoryID)
	v.Check(validate.IsUUID(f.SubcategoryID) && err == nil && sub.CategoryID == f.CategoryID, "subcategory_id",
		"Choose a subcategory of the selected category.")

	if !v.OK() {
		f.Errors = v.Errors
		if err := m.loadTerms(c, &f); err != nil {
			return err
		}
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, AdminProductForm(f))
	}
	p := &Product{ID: id, BrandID: f.BrandID, CategoryID: f.CategoryID, SubcategoryID: f.SubcategoryID, Name: f.Name,
		Price: price, Original: original, Unit: unit, Description: f.Desc, Photos: f.Photos, Active: f.Active,
		StockStatus: f.StockStatus, StockQty: qty, StockNote: f.StockNote}
	if p.Photos == nil {
		p.Photos = []string{}
	}
	if err := m.Repo.SaveProduct(ctx, p); err != nil {
		return notFound(err)
	}
	audit.Log(ctx, m.Repo.pool, httpx.UserID(c), "product.save", p.ID, nil, c.IP())
	httpx.Toast(c, "success", "Product saved.")
	if c.FormValue("then") == "new" {
		return httpx.Redirect(c, "/admin/products/new")
	}
	return httpx.Redirect(c, "/admin/products")
}

func (m *Module) productDelete(c fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	if err := m.Repo.DeleteProduct(c.Context(), id); err != nil {
		return notFound(err)
	}
	audit.Log(c.Context(), m.Repo.pool, httpx.UserID(c), "product.delete", id, nil, c.IP())
	httpx.Toast(c, "success", "Product deleted. Past orders keep their copy of name and price.")
	if httpx.IsHTMX(c) && c.FormValue("from") == "list" {
		return c.SendString("")
	}
	return httpx.Redirect(c, "/admin/products")
}

// productStock is the inline inventory editor on the products list.
func (m *Module) productStock(c fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	status := c.FormValue("stock_status")
	qty, err := strconv.Atoi(c.FormValue("stock_qty"))
	note := strings.TrimSpace(c.FormValue("stock_note"))
	if err != nil || qty < 0 || len(note) > 500 || validate.New().OneOf("s", status, StockStatuses...).OK() == false {
		return fiber.NewError(fiber.StatusUnprocessableEntity, "Check the stock values.")
	}
	if err := m.Repo.UpdateStock(c.Context(), id, status, qty, note); err != nil {
		return notFound(err)
	}
	if v := c.FormValue("active"); v != "" {
		if err := m.Repo.SetActive(c.Context(), id, v == "on"); err != nil {
			return err
		}
	}
	httpx.Toast(c, "success", "Stock updated.")
	return c.SendStatus(fiber.StatusNoContent)
}

// --- brands / categories / subcategories -------------------------------------------------

func tableParam(c fiber.Ctx) (string, error) {
	t := c.Params("table")
	if !validTable(t) {
		return "", fiber.ErrNotFound
	}
	return t, nil
}

func (m *Module) terms(c fiber.Ctx) error {
	table, err := tableParam(c)
	if err != nil {
		return err
	}
	list, err := m.Repo.Terms(c.Context(), table)
	if err != nil {
		return err
	}
	var cats []Term
	if table == Subcategories {
		if cats, err = m.Repo.Terms(c.Context(), Categories); err != nil {
			return err
		}
	}
	return httpx.Render(c, AdminTerms(table, list, cats, m.pics(c, termPhotos(list)...)))
}

type TermForm struct {
	Table    string
	Term     Term
	Cats     []Term
	Affected int
	Photo    *media.Media
	Errors   validate.Errors
}

func (m *Module) termForm(c fiber.Ctx) error {
	table, err := tableParam(c)
	if err != nil {
		return err
	}
	f := TermForm{Table: table, Errors: validate.Errors{}, Term: Term{CategoryID: c.Query("category")}}
	if c.Params("id") != "" {
		id, err := idParam(c)
		if err != nil {
			return err
		}
		t, err := m.Repo.Term(c.Context(), table, id)
		if err != nil {
			return notFound(err)
		}
		f.Term, f.Affected = *t, t.Products
	}
	return m.renderTermForm(c, f)
}

func (m *Module) renderTermForm(c fiber.Ctx, f TermForm) error {
	if f.Table == Subcategories {
		var err error
		if f.Cats, err = m.Repo.Terms(c.Context(), Categories); err != nil {
			return err
		}
	}
	if f.Term.PhotoID != nil {
		f.Photo = m.pics(c, f.Term.PhotoID)[*f.Term.PhotoID]
	}
	return httpx.Render(c, AdminTermForm(f))
}

func (m *Module) termSave(c fiber.Ctx) error {
	table, err := tableParam(c)
	if err != nil {
		return err
	}
	f := TermForm{Table: table}
	if c.Params("id") != "" {
		id, err := idParam(c)
		if err != nil {
			return err
		}
		old, err := m.Repo.Term(c.Context(), table, id)
		if err != nil {
			return notFound(err)
		}
		f.Term, f.Affected = *old, old.Products
	}
	f.Term.Name = strings.TrimSpace(c.FormValue("name"))
	f.Term.NameHI = strings.TrimSpace(c.FormValue("name_hi"))
	f.Term.NameMR = strings.TrimSpace(c.FormValue("name_mr"))
	v := validate.New().Required("name", f.Term.Name).MaxLen("name", f.Term.Name, 120).
		MaxLen("name_hi", f.Term.NameHI, 120).MaxLen("name_mr", f.Term.NameMR, 120)
	if table == Subcategories {
		f.Term.CategoryID = c.FormValue("category_id")
		_, err := m.Repo.Term(c.Context(), Categories, f.Term.CategoryID)
		v.Check(validate.IsUUID(f.Term.CategoryID) && err == nil, "category_id", "Choose a category.")
	}
	if c.FormValue("remove_photo") == "on" {
		f.Term.PhotoID = nil
	}
	if ids := m.uploadPhotos(c, "photo", v); len(ids) > 0 {
		f.Term.PhotoID = &ids[0]
	}
	if v.OK() {
		err := m.Repo.SaveTerm(c.Context(), table, &f.Term)
		if database.IsUniqueViolation(err) {
			v.Add("name", "That name already exists.")
		} else if err != nil {
			return notFound(err)
		}
	}
	if !v.OK() {
		f.Errors = v.Errors
		c.Status(fiber.StatusUnprocessableEntity)
		return m.renderTermForm(c, f)
	}
	audit.Log(c.Context(), m.Repo.pool, httpx.UserID(c), table+".save", f.Term.ID, map[string]any{"products": f.Affected}, c.IP())
	msg := "Saved."
	if f.Affected > 0 {
		msg = "Saved. " + strconv.Itoa(f.Affected) + " products now show the updated details."
	}
	httpx.Toast(c, "success", msg)
	return httpx.Redirect(c, "/admin/t/"+table)
}

type TermDeleteView struct {
	Table    string
	Term     Term
	Affected int
	Others   []Term // replacement options (same table, excluding this one)
	Cats     []Term // categories: replacement category list
	Subs     []Term // categories: replacement subcategory list (filtered by Alpine)
	Error    string
}

func (m *Module) termDeleteView(c fiber.Ctx) (TermDeleteView, error) {
	table, err := tableParam(c)
	if err != nil {
		return TermDeleteView{}, err
	}
	id, err := idParam(c)
	if err != nil {
		return TermDeleteView{}, err
	}
	t, err := m.Repo.Term(c.Context(), table, id)
	if err != nil {
		return TermDeleteView{}, notFound(err)
	}
	v := TermDeleteView{Table: table, Term: *t, Affected: t.Products}
	all, err := m.Repo.Terms(c.Context(), table)
	if err != nil {
		return v, err
	}
	for _, o := range all {
		if o.ID != id {
			v.Others = append(v.Others, o)
		}
	}
	if table == Categories {
		v.Cats = v.Others
		subs, err := m.Repo.Terms(c.Context(), Subcategories)
		if err != nil {
			return v, err
		}
		for _, s := range subs {
			if s.CategoryID != id {
				v.Subs = append(v.Subs, s)
			}
		}
	}
	if table == Subcategories {
		v.Cats, err = m.Repo.Terms(c.Context(), Categories)
	}
	return v, err
}

func (m *Module) termDeletePage(c fiber.Ctx) error {
	v, err := m.termDeleteView(c)
	if err != nil {
		return err
	}
	return httpx.Render(c, AdminTermDelete(v))
}

func (m *Module) termDelete(c fiber.Ctx) error {
	v, err := m.termDeleteView(c)
	if err != nil {
		return err
	}
	repl, replSub := c.FormValue("replace"), c.FormValue("replace_sub")
	if (repl != "" && !validate.IsUUID(repl)) || (replSub != "" && !validate.IsUUID(replSub)) {
		return fiber.ErrUnprocessableEntity
	}
	err = m.Repo.DeleteTerm(c.Context(), v.Table, v.Term.ID, repl, replSub)
	if errors.Is(err, ErrNeedReplacement) || database.IsNotFound(err) && v.Affected > 0 {
		v.Error = "Choose where the " + strconv.Itoa(v.Affected) + " affected products should move before deleting."
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, AdminTermDelete(v))
	}
	if err != nil {
		return notFound(err)
	}
	audit.Log(c.Context(), m.Repo.pool, httpx.UserID(c), v.Table+".delete", v.Term.ID, map[string]any{"moved": v.Affected}, c.IP())
	httpx.Toast(c, "success", "Deleted. "+strconv.Itoa(v.Affected)+" products were moved.")
	return httpx.Redirect(c, "/admin/t/"+v.Table)
}

// --- orders, callbacks, customers ----------------------------------------------------------

func (m *Module) adminOrders(c fiber.Ctx) error {
	page, err := m.Orders.AdminList(c.Context(), OrderSpec.Parse(httpx.Query(c)))
	if err != nil {
		return err
	}
	if httpx.IsPartial(c) {
		return httpx.Render(c, AdminOrderResults(page))
	}
	return httpx.Render(c, AdminOrders(page))
}

func (m *Module) adminOrder(c fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	ord, err := m.Orders.Get(c.Context(), id, "")
	if err != nil {
		return notFound(err)
	}
	return httpx.Render(c, AdminOrder(ord, validate.Errors{}))
}

func (m *Module) adminOrderUpdate(c fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	status, note := c.FormValue("status"), strings.TrimSpace(c.FormValue("admin_note"))
	v := validate.New().OneOf("status", status, OrderStatuses...).MaxLen("admin_note", note, 2000)
	if !v.OK() {
		ord, err := m.Orders.Get(c.Context(), id, "")
		if err != nil {
			return notFound(err)
		}
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, AdminOrder(ord, v.Errors))
	}
	if err := m.Orders.Update(c.Context(), id, status, note); err != nil {
		return notFound(err)
	}
	audit.Log(c.Context(), m.Repo.pool, httpx.UserID(c), "order.update", id, map[string]any{"status": status}, c.IP())
	httpx.Toast(c, "success", "Order updated.")
	return httpx.Redirect(c, "/admin/orders/"+id)
}

func (m *Module) adminCallbacks(c fiber.Ctx) error {
	list, err := m.Orders.Callbacks(c.Context(), "")
	if err != nil {
		return err
	}
	return httpx.Render(c, AdminCallbacks(list))
}

func (m *Module) adminCallbackDone(c fiber.Ctx) error {
	id, err := idParam(c)
	if err != nil {
		return err
	}
	status := c.FormValue("status", "done")
	if status != "done" && status != "new" {
		return fiber.ErrUnprocessableEntity
	}
	if err := m.Orders.SetCallbackStatus(c.Context(), id, status); err != nil {
		return notFound(err)
	}
	httpx.Toast(c, "success", "Callback marked "+status+".")
	return httpx.Redirect(c, "/admin/callbacks")
}

func (m *Module) adminCustomers(c fiber.Ctx) error {
	list, err := m.Orders.Customers(c.Context())
	if err != nil {
		return err
	}
	return httpx.Render(c, AdminCustomers(list))
}

// --- settings --------------------------------------------------------------------------------

func (m *Module) settingsPage(c fiber.Ctx) error {
	vals := m.Settings.All()
	return httpx.Render(c, AdminSettings(vals, m.settingPics(c, vals), validate.Errors{}))
}

// settingPics loads the media of every "photo" setting (logo, owner photo), keyed by setting key.
func (m *Module) settingPics(c fiber.Ctx, vals map[string]string) map[string]*media.Media {
	out := map[string]*media.Media{}
	for _, f := range SettingKeys {
		if id := vals[f.Key]; f.Type == "photo" && validate.IsUUID(id) {
			out[f.Key] = m.pics(c, &id)[id]
		}
	}
	return out
}

func (m *Module) settingsSave(c fiber.Ctx) error {
	vals := map[string]string{}
	v := validate.New()
	for _, f := range SettingKeys {
		val := strings.TrimSpace(c.FormValue(f.Key))
		max := 300
		if f.Type == "textarea" {
			max = 10000
		}
		v.MaxLen(f.Key, val, max)
		switch f.Type {
		case "url":
			v.Check(val == "" || strings.HasPrefix(val, "https://"), f.Key, "Use a full https:// link.")
		case "time":
			v.Check(val == "" || len(val) == 5 && val[2] == ':', f.Key, "Use HH:MM, e.g. 09:00.")
		case "email":
			v.Check(val == "" || validate.IsEmail(val), f.Key, "Enter a valid email.")
		}
		vals[f.Key] = val
	}
	cur := m.Settings.All()
	for _, f := range SettingKeys {
		if f.Type != "photo" {
			continue
		}
		vals[f.Key] = cur[f.Key] // never taken from the form: only an upload or "remove" changes it
		if c.FormValue("remove_"+f.Key) == "on" {
			vals[f.Key] = ""
		}
		if ids := m.uploadPhotos(c, f.Key+"_file", v); len(ids) > 0 {
			vals[f.Key] = ids[0]
		}
	}
	if !v.OK() {
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, AdminSettings(vals, m.settingPics(c, vals), v.Errors))
	}
	if err := m.Settings.Save(c.Context(), vals); err != nil {
		return err
	}
	audit.Log(c.Context(), m.Repo.pool, httpx.UserID(c), "settings.save", "", nil, c.IP())
	httpx.Toast(c, "success", "Settings saved. The website shows them right away.")
	return httpx.Redirect(c, "/admin/settings")
}

func (m *Module) poster(c fiber.Ctx) error {
	return httpx.Render(c, AdminPoster(m.BaseURL))
}
