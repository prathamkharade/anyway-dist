package shop

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"app/internal/auth"
	"app/internal/database"
	"app/internal/httpx"
	"app/internal/i18n"
	"app/internal/listing"
	"app/internal/media"
	"app/internal/seo"
	"app/internal/validate"
	staticfs "app/static"
)

// Module bundles everything the storefront needs.
type Module struct {
	Repo     *Repo
	Orders   *Orders
	Settings *Settings
	Media    *media.Service
	Auth     *auth.Service
	Secure   bool // cookies over https only
	BaseURL  string
	AppName  string
}

// Routes registers storefront + admin routes. requireAuth comes from internal/web.
func (m *Module) Routes(app fiber.Router, requireAuth fiber.Handler) {
	app.Get("/", m.home)
	app.Get("/lang/:code", m.setLang)
	app.Get("/categories", m.categories)
	app.Get("/categories/brands", m.brands)
	app.Get("/categories/:id", m.category)
	app.Get("/products", m.list("all"))
	app.Get("/brand/:id", m.list("brand"))
	app.Get("/sub/:id", m.list("sub"))
	app.Get("/p/:id", m.product)
	app.Get("/about", m.about)
	app.Get("/logo", m.logo)
	app.Get("/help", m.help)
	app.Post("/callback", m.callback)
	app.Get("/cart", m.cart)
	app.Post("/cart", m.cartSet)

	app.Get("/checkout", requireAuth, m.checkoutPage)
	app.Post("/checkout", requireAuth, m.checkout)
	app.Get("/orders/:id", requireAuth, m.orderDone)
	app.Get("/account", requireAuth, m.account)
	app.Post("/account/details", requireAuth, m.saveDetails)

	m.adminRoutes(app)
}

// pics loads the media rows for a list of photo ids (one query).
func (m *Module) pics(c fiber.Ctx, ids ...*string) map[string]*media.Media {
	var list []string
	for _, id := range ids {
		if id != nil {
			list = append(list, *id)
		}
	}
	out, err := m.Media.GetMany(c.Context(), list)
	if err != nil {
		return map[string]*media.Media{}
	}
	return out
}

func cardPhotos(cards []Card) []*string {
	out := make([]*string, len(cards))
	for i := range cards {
		out[i] = cards[i].Photo
	}
	return out
}

func termPhotos(ts []Term) []*string {
	out := make([]*string, len(ts))
	for i := range ts {
		out[i] = ts[i].PhotoID
	}
	return out
}

func publicCache(c fiber.Ctx) {
	if httpx.User(c) == nil {
		c.Set(fiber.HeaderCacheControl, "private, no-cache") // cart count / language vary per visitor
	}
}

func (m *Module) home(c fiber.Ctx) error {
	cats, err := m.Repo.Terms(c.Context(), Categories)
	if err != nil {
		return err
	}
	brands, err := m.Repo.Terms(c.Context(), Brands)
	if err != nil {
		return err
	}
	pop, err := m.Repo.Popular(c.Context(), 8)
	if err != nil {
		return err
	}
	vd := httpx.VD(c.Context())
	httpx.SetMeta(c, seo.Meta{
		Title: i18n.T(c.Context(), "home.hero_title"), Description: i18n.Tf(c.Context(), "home.hero_sub", vd.Site.OwnerName), Path: "/",
		JSONLD: []any{m.localBusiness(vd.AppName, vd.Site), seo.WebSite(vd.AppName, m.BaseURL)},
	})
	publicCache(c)
	ids := append(cardPhotos(pop), termPhotos(cats)...)
	if vd.Site.OwnerPhoto != "" {
		ids = append(ids, &vd.Site.OwnerPhoto)
	}
	return httpx.Render(c, HomePage(cats, len(brands), pop, m.pics(c, ids...)))
}

func (m *Module) localBusiness(name string, s httpx.Site) map[string]any {
	lb := map[string]any{"@context": "https://schema.org", "@type": "Store", "name": name, "url": m.BaseURL,
		"telephone": s.Phone, "address": s.Address, "priceRange": "₹₹", "logo": m.BaseURL + "/logo"}
	if s.Email != "" {
		lb["email"] = s.Email
	}
	if s.MapURL != "" {
		lb["hasMap"] = s.MapURL
	}
	if s.Opens != "" && s.Closes != "" {
		lb["openingHours"] = "Mo-Su " + s.Opens + "-" + s.Closes
	}
	var same []string
	for _, u := range []string{s.Facebook, s.Instagram, s.YouTube} {
		if u != "" {
			same = append(same, u)
		}
	}
	if len(same) > 0 {
		lb["sameAs"] = same
	}
	return lb
}

func (m *Module) setLang(c fiber.Ctx) error {
	code := c.Params("code")
	if !i18n.Valid(code) {
		return fiber.ErrNotFound
	}
	c.Cookie(&fiber.Cookie{Name: "lang", Value: code, Path: "/", HTTPOnly: true, Secure: m.Secure,
		SameSite: fiber.CookieSameSiteLaxMode, MaxAge: int((365 * 24 * time.Hour).Seconds())})
	if u := httpx.User(c); u != nil {
		m.Auth.SetLocale(c.Context(), u.UserID, code)
	}
	next := c.Query("next", "/")
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		next = "/"
	}
	return c.Redirect().Status(fiber.StatusSeeOther).To(next)
}

func (m *Module) categories(c fiber.Ctx) error {
	cats, err := m.Repo.Terms(c.Context(), Categories)
	if err != nil {
		return err
	}
	brands, err := m.Repo.Terms(c.Context(), Brands)
	if err != nil {
		return err
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "cat.title"), Description: "Tractor and farm machinery spare parts by category and brand.", Path: "/categories"})
	publicCache(c)
	ids := termPhotos(cats)
	if len(brands) > 0 {
		ids = append(ids, brands[0].PhotoID)
	}
	return httpx.Render(c, CategoriesPage(cats, brands, m.pics(c, ids...)))
}

func (m *Module) brands(c fiber.Ctx) error {
	brands, err := m.Repo.Terms(c.Context(), Brands)
	if err != nil {
		return err
	}
	ctx := c.Context()
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(ctx, "cat.brands"), Description: "Spare parts by brand.", Path: "/categories/brands",
		JSONLD: []any{seo.Breadcrumbs(m.BaseURL, [][2]string{{i18n.T(ctx, "cat.title"), "/categories"}, {i18n.T(ctx, "cat.brands"), "/categories/brands"}})}})
	publicCache(c)
	return httpx.Render(c, TermGrid(i18n.T(ctx, "cat.brands"), brands, "/brand/", m.pics(c, termPhotos(brands)...)))
}

func (m *Module) category(c fiber.Ctx) error {
	id := c.Params("id")
	if !validate.IsUUID(id) {
		return fiber.ErrNotFound
	}
	cat, err := m.Repo.Term(c.Context(), Categories, id)
	if err != nil {
		return fiber.ErrNotFound
	}
	all, err := m.Repo.Terms(c.Context(), Subcategories)
	if err != nil {
		return err
	}
	var subs []Term
	for _, s := range all {
		if s.CategoryID == id {
			subs = append(subs, s)
		}
	}
	ctx := c.Context()
	name := i18n.Pick(ctx, cat.Name, cat.NameHI, cat.NameMR)
	httpx.SetMeta(c, seo.Meta{Title: name, Description: name + " – spare parts and machines. Free advice on call.", Path: "/categories/" + id,
		JSONLD: []any{seo.Breadcrumbs(m.BaseURL, [][2]string{{i18n.T(ctx, "cat.title"), "/categories"}, {name, "/categories/" + id}})}})
	publicCache(c)
	return httpx.Render(c, TermGrid(name, subs, "/sub/", m.pics(c, termPhotos(subs)...)))
}

// ListView is everything the product list template needs.
type ListView struct {
	Kind     string // all | brand | sub
	Title    string
	Base     string // URL of this list
	Page     listing.Page[Card]
	Pics     map[string]*media.Media
	Brands   []Term // brand filter options (sub page / all)
	Cats     []Term // category filter (brand page / all)
	Subs     []Term // subcategory filter (brand page / all)
	Selected url.Values
}

// list serves /products, /brand/:id and /sub/:id (full page, or the #results fragment for htmx).
func (m *Module) list(kind string) fiber.Handler {
	return func(c fiber.Ctx) error {
		ctx := c.Context()
		q := httpx.Query(c)
		for _, k := range []string{"brand", "cat", "sub"} { // ids reach SQL as uuid: drop anything else
			var keep []string
			for _, v := range q[k] {
				if validate.IsUUID(v) {
					keep = append(keep, v)
				}
			}
			q[k] = keep
		}
		lv := ListView{Kind: kind, Selected: q}
		scope, args := "", []any{}
		switch kind {
		case "brand", "sub":
			id := c.Params("id")
			if !validate.IsUUID(id) {
				return fiber.ErrNotFound
			}
			table := Brands
			if kind == "sub" {
				table = Subcategories
			}
			t, err := m.Repo.Term(ctx, table, id)
			if err != nil {
				return fiber.ErrNotFound
			}
			lv.Title, lv.Base = i18n.Pick(ctx, t.Name, t.NameHI, t.NameMR), "/"+kind+"/"+id
			scope, args = fk(table)+" = $1", []any{id}
		default:
			lv.Title, lv.Base = i18n.T(ctx, "list.title"), "/products"
		}
		p := PublicSpec.Parse(q)
		page, err := m.Repo.Cards(ctx, p, scope, args...)
		if err != nil {
			return err
		}
		lv.Page, lv.Pics = page, m.pics(c, cardPhotos(page.Items)...)
		if httpx.IsPartial(c) {
			return httpx.Render(c, Results(lv))
		}
		if kind != "sub" {
			if lv.Cats, err = m.Repo.Terms(ctx, Categories); err != nil {
				return err
			}
			if lv.Subs, err = m.Repo.Terms(ctx, Subcategories); err != nil {
				return err
			}
		}
		if kind == "sub" {
			lv.Brands, err = m.Repo.FacetBrands(ctx, "subcategory_id", c.Params("id"))
		} else if kind == "all" {
			lv.Brands, err = m.Repo.Terms(ctx, Brands)
		}
		if err != nil {
			return err
		}
		httpx.SetMeta(c, seo.Meta{Title: lv.Title, Description: lv.Title + " – prices, photos and free advice on call.", Path: lv.Base,
			NoIndex: p.Active()})
		publicCache(c)
		return httpx.Render(c, ListPage(lv))
	}
}

// ProductView is the product detail page model.
type ProductView struct {
	P        *Product
	Brand    *Term
	Category *Term
	Sub      *Term
	Photos   []*media.Media
	Related  []Card
	Pics     map[string]*media.Media
	InCart   int
}

func (m *Module) product(c fiber.Ctx) error {
	id := c.Params("id")
	if !validate.IsUUID(id) {
		return fiber.ErrNotFound
	}
	ctx := c.Context()
	p, err := m.Repo.Product(ctx, id)
	if err != nil || !p.Active {
		return fiber.ErrNotFound
	}
	v := ProductView{P: p, InCart: ReadCart(c).Qty(id)}
	v.Brand, _ = m.Repo.Term(ctx, Brands, p.BrandID)
	v.Category, _ = m.Repo.Term(ctx, Categories, p.CategoryID)
	v.Sub, _ = m.Repo.Term(ctx, Subcategories, p.SubcategoryID)
	if v.Related, err = m.Repo.Related(ctx, p, 4); err != nil {
		return err
	}
	ids := cardPhotos(v.Related)
	for i := range p.Photos {
		ids = append(ids, &p.Photos[i])
	}
	v.Pics = m.pics(c, ids...)
	for _, ph := range p.Photos {
		if mm, ok := v.Pics[ph]; ok && mm.Status == "ready" {
			v.Photos = append(v.Photos, mm)
		}
	}
	// Clone: Fiber's c.Params strings point into the request buffer, which is reused after
	// the handler returns – the goroutine would otherwise read another request's bytes.
	go m.Repo.Viewed(context.WithoutCancel(ctx), strings.Clone(id))

	vd := httpx.VD(ctx)
	img := ""
	if len(v.Photos) > 0 {
		img = seo.Abs(vd.BaseURL, v.Photos[0].URL(v.Photos[0].Best()))
	}
	brand := ""
	if v.Brand != nil {
		brand = v.Brand.Name
	}
	ld := map[string]any{"@context": "https://schema.org", "@type": "Product", "name": p.Name, "description": excerpt(p.Description, 300),
		"brand": map[string]any{"@type": "Brand", "name": brand},
		"offers": map[string]any{"@type": "Offer", "priceCurrency": "INR", "price": RupeesInput(p.Price), "url": m.BaseURL + "/p/" + p.ID,
			"availability": "https://schema.org/InStock"}}
	if img != "" {
		ld["image"] = img
	}
	httpx.SetMeta(c, seo.Meta{Title: p.Name, Description: excerpt(p.Description, 160), Path: "/p/" + p.ID, Image: img, Type: "product",
		JSONLD: []any{ld}})
	publicCache(c)
	return httpx.Render(c, ProductPage(v))
}

// logo redirects to the admin-uploaded shop logo (Settings), or the built-in SVG.
// One stable URL for the header, Google (JSON-LD "logo") and social previews.
func (m *Module) logo(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "public, max-age=300")
	if id := httpx.VD(c.Context()).Site.Logo; validate.IsUUID(id) {
		if md := m.pics(c, &id)[id]; md != nil && md.Status == "ready" {
			return c.Redirect().Status(fiber.StatusFound).To(md.URL(smallest(md)))
		}
	}
	return c.Redirect().Status(fiber.StatusFound).To(staticfs.Path("img/logo.svg"))
}

func (m *Module) about(c fiber.Ctx) error {
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "about.title"), Description: "Who we are, where to find the shop and how to reach us.", Path: "/about",
		JSONLD: []any{m.localBusiness(httpx.VD(c.Context()).AppName, httpx.VD(c.Context()).Site)}})
	publicCache(c)
	s := httpx.VD(c.Context()).Site
	return httpx.Render(c, AboutPage(m.pics(c, &s.OwnerPhoto)))
}

func (m *Module) help(c fiber.Ctx) error {
	ctx := c.Context()
	qa := map[string]string{}
	for _, f := range HelpFAQ(httpx.VD(ctx).Lang) {
		qa[f[0]] = f[1]
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(ctx, "help.title"), Description: "Which part fits my tractor, subsidies, seasonal checks – free answers from the shop owner.",
		Path: "/help", JSONLD: []any{seo.FAQ(qa)}})
	publicCache(c)
	return httpx.Render(c, HelpPage())
}

// --- callback requests ---------------------------------------------------------------

func (m *Module) callback(c fiber.Ctx) error {
	ctx := c.Context()
	f := CallbackForm{
		Name: strings.TrimSpace(c.FormValue("name")), Phone: strings.TrimSpace(c.FormValue("phone")),
		Topic: c.FormValue("topic", "other"), Time: c.FormValue("time", "now"), ProductID: c.FormValue("product_id"),
	}
	if c.FormValue("website") != "" { // honeypot
		return httpx.Render(c, CallbackDone())
	}
	phone := auth.NormalizeIndianPhone(f.Phone)
	v := validate.New().Required("name", f.Name).MaxLen("name", f.Name, 100).
		OneOf("topic", f.Topic, Topics...).OneOf("time", f.Time, Times...)
	v.Check(phone != "", "phone", i18n.T(ctx, "login.bad_phone"))
	if f.ProductID != "" && !validate.IsUUID(f.ProductID) {
		f.ProductID = ""
	}
	if !v.OK() {
		f.Errors = v.Errors
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, CallbackFormView(f))
	}
	cb := &Callback{Name: f.Name, Phone: phone, Topic: f.Topic, PreferredTime: f.Time}
	if f.ProductID != "" {
		if _, err := m.Repo.Product(ctx, f.ProductID); err == nil {
			cb.ProductID = &f.ProductID
		}
	}
	if err := m.Orders.AddCallback(ctx, httpx.UserID(c), cb); err != nil {
		return err
	}
	if !httpx.IsHTMX(c) {
		httpx.SetFlash(c, "success", i18n.T(ctx, "cb.done"))
		return httpx.Redirect(c, "/")
	}
	return httpx.Render(c, CallbackDone())
}

type CallbackForm struct {
	Name, Phone, Topic, Time, ProductID string
	Errors                              validate.Errors
}

// --- cart & checkout -----------------------------------------------------------------

// CartView lines with current prices.
type CartView struct {
	Lines []CartItem
	Total int64
	Pics  map[string]*media.Media
}

type CartItem struct {
	Card Card
	Qty  int
}

func (m *Module) cartView(c fiber.Ctx, cart Cart) (CartView, error) {
	cards, err := m.Repo.CardsByIDs(c.Context(), cart.IDs())
	if err != nil {
		return CartView{}, err
	}
	var v CartView
	var photos []*string
	for _, l := range cart.Lines {
		card, ok := cards[l.ProductID]
		if !ok {
			continue // product removed or hidden since it was added
		}
		v.Lines = append(v.Lines, CartItem{Card: card, Qty: l.Qty})
		v.Total += card.Price * int64(l.Qty)
		photos = append(photos, card.Photo)
	}
	v.Pics = m.pics(c, photos...)
	return v, nil
}

func (m *Module) cart(c fiber.Ctx) error {
	v, err := m.cartView(c, ReadCart(c))
	if err != nil {
		return err
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "cart.title"), NoIndex: true})
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return httpx.Render(c, CartPage(v))
}

// cartSet adds (mode=add) or sets (mode=set) a product quantity. Back to the referring page.
func (m *Module) cartSet(c fiber.Ctx) error {
	id := c.FormValue("product_id")
	if !validate.IsUUID(id) {
		return fiber.ErrNotFound
	}
	qty, _ := strconv.Atoi(c.FormValue("qty", "1"))
	cart := ReadCart(c)
	if c.FormValue("mode") == "add" {
		if p, err := m.Repo.Product(c.Context(), id); err != nil || !p.Active {
			return fiber.ErrNotFound
		}
		if qty < 1 {
			qty = 1
		}
		qty += cart.Qty(id)
	}
	cart.Set(id, qty)
	WriteCart(c, cart, m.Secure)
	if c.FormValue("mode") == "add" {
		httpx.Toast(c, "success", i18n.T(c.Context(), "cart.added"))
		return httpx.Redirect(c, "/p/"+id)
	}
	return httpx.Redirect(c, "/cart")
}

// CheckoutView: the items being ordered (one product via ?buy= or the whole cart).
type CheckoutView struct {
	Cart    CartView
	Buy     string
	BuyQty  int
	Name    string
	Address string
	Note    string
	Errors  validate.Errors
}

func (m *Module) checkoutItems(c fiber.Ctx, buy string, qty int) (CartView, error) {
	if buy != "" {
		if !validate.IsUUID(buy) {
			return CartView{}, fiber.ErrNotFound
		}
		if qty < 1 || qty > MaxQty {
			qty = 1
		}
		return m.cartView(c, Cart{Lines: []CartLine{{ProductID: buy, Qty: qty}}})
	}
	return m.cartView(c, ReadCart(c))
}

func (m *Module) checkoutPage(c fiber.Ctx) error {
	qty, _ := strconv.Atoi(c.Query("qty", "1"))
	v := CheckoutView{Buy: c.Query("buy"), BuyQty: qty, Errors: validate.Errors{}}
	var err error
	if v.Cart, err = m.checkoutItems(c, v.Buy, qty); err != nil {
		return err
	}
	if len(v.Cart.Lines) == 0 {
		return httpx.Redirect(c, "/cart")
	}
	if u, err := m.Auth.GetUser(c.Context(), httpx.UserID(c)); err == nil {
		v.Name = u.Name
	}
	v.Address, _ = m.Auth.Address(c.Context(), httpx.UserID(c))
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "co.title"), NoIndex: true})
	return httpx.Render(c, CheckoutPage(v))
}

func (m *Module) checkout(c fiber.Ctx) error {
	ctx := c.Context()
	qty, _ := strconv.Atoi(c.FormValue("qty", "1"))
	v := CheckoutView{Buy: c.FormValue("buy"), BuyQty: qty, Name: strings.TrimSpace(c.FormValue("name")),
		Address: strings.TrimSpace(c.FormValue("address")), Note: strings.TrimSpace(c.FormValue("note"))}
	var err error
	if v.Cart, err = m.checkoutItems(c, v.Buy, qty); err != nil {
		return err
	}
	if len(v.Cart.Lines) == 0 {
		return httpx.Redirect(c, "/cart")
	}
	val := validate.New().MaxLen("name", v.Name, 100).MaxLen("address", v.Address, 500).MaxLen("note", v.Note, 1000)
	val.Check(v.Name != "", "name", i18n.T(ctx, "co.req_name")).Check(len(v.Address) >= 5, "address", i18n.T(ctx, "co.req_addr"))
	if !val.OK() {
		v.Errors = val.Errors
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, CheckoutPage(v))
	}
	ord := &Order{OwnerID: httpx.UserID(c), Name: v.Name, Address: v.Address, Note: v.Note}
	for _, l := range v.Cart.Lines {
		id := l.Card.ID
		ord.Items = append(ord.Items, OrderItem{ProductID: &id, Name: l.Card.Name, Price: l.Card.Price, Unit: l.Card.Unit, Qty: l.Qty})
	}
	if err := m.Orders.Create(ctx, ord); err != nil {
		return err
	}
	_ = m.Auth.UpdateCustomer(ctx, ord.OwnerID, v.Name, v.Address) // remember for next time
	if v.Buy == "" {
		WriteCart(c, Cart{}, m.Secure)
	}
	return httpx.Redirect(c, "/orders/"+ord.ID)
}

func (m *Module) orderDone(c fiber.Ctx) error {
	id := c.Params("id")
	if !validate.IsUUID(id) {
		return fiber.ErrNotFound
	}
	ord, err := m.Orders.Get(c.Context(), id, httpx.UserID(c))
	if err != nil {
		if database.IsNotFound(err) {
			return fiber.ErrNotFound
		}
		return err
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "done.title"), NoIndex: true})
	return httpx.Render(c, OrderPage(ord))
}

// --- account ---------------------------------------------------------------------------

type AccountView struct {
	User    *auth.User
	Address string
	Orders  []*Order
	Errors  validate.Errors
}

func (m *Module) accountView(c fiber.Ctx) (AccountView, error) {
	u, err := m.Auth.GetUser(c.Context(), httpx.UserID(c))
	if err != nil {
		return AccountView{}, err
	}
	addr, _ := m.Auth.Address(c.Context(), u.ID)
	orders, err := m.Orders.ByOwner(c.Context(), u.ID)
	return AccountView{User: u, Address: addr, Orders: orders, Errors: validate.Errors{}}, err
}

func (m *Module) account(c fiber.Ctx) error {
	if httpx.User(c).IsAdmin() {
		return httpx.Redirect(c, "/admin")
	}
	v, err := m.accountView(c)
	if database.IsNotFound(err) {
		return httpx.Redirect(c, "/login")
	}
	if err != nil {
		return err
	}
	httpx.SetMeta(c, seo.Meta{Title: i18n.T(c.Context(), "acc.title"), NoIndex: true})
	return httpx.Render(c, AccountPage(v))
}

func (m *Module) saveDetails(c fiber.Ctx) error {
	name, addr := strings.TrimSpace(c.FormValue("name")), strings.TrimSpace(c.FormValue("address"))
	val := validate.New().MaxLen("name", name, 100).MaxLen("address", addr, 500)
	if !val.OK() {
		v, err := m.accountView(c)
		if err != nil {
			return err
		}
		v.Errors = val.Errors
		c.Status(fiber.StatusUnprocessableEntity)
		return httpx.Render(c, AccountPage(v))
	}
	if err := m.Auth.UpdateCustomer(c.Context(), httpx.UserID(c), name, addr); err != nil {
		return err
	}
	httpx.Toast(c, "success", i18n.T(c.Context(), "acc.saved"))
	return httpx.Redirect(c, "/account")
}

func excerpt(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
