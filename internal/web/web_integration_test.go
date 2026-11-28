//go:build integration

// Integration tests: real Postgres, real HTTP stack (app.Test, no network).
// Run: make test-integration   (needs TEST_DATABASE_URL, set automatically)
package web

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"app/internal/auth"
	"app/internal/config"
	"app/internal/database"
	"app/internal/jobs"
	"app/internal/media"
	"app/internal/notify"
	"app/internal/privacy"
	"app/internal/security"
	"app/internal/shop"
	"app/internal/storage"
)

type env struct {
	t    *testing.T
	srv  *Server
	keys *security.Keyring
	cfg  *config.Config
}

func key() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func setup(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool, err := database.Open(ctx, dsn, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool, log); err != nil {
		t.Fatal(err)
	}
	jwtKey, _ := base64.StdEncoding.DecodeString(key())
	bidx, _ := base64.StdEncoding.DecodeString(key())
	cfg := &config.Config{Env: "test", AppName: "Test", BaseURL: "http://localhost:8080", JWTSecret: jwtKey, BlindIndexKey: bidx,
		EncryptionKeys: "v1:" + key(), AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour, MediaMaxUploadMB: 5,
		DefaultLocale: "en", AICrawlers: "search-only"}
	keys, err := security.NewKeyring(cfg.EncryptionKeys)
	if err != nil {
		t.Fatal(err)
	}
	q := jobs.New(pool, keys, log)
	store, _ := storage.NewLocal(t.TempDir())
	ms := media.NewService(pool, store, media.NewProcessor(media.Options{}), q, keys, log, 5, false, "")
	a := auth.New(pool, keys, cfg, q, log)
	settings, err := shop.NewSettings(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	mod := &shop.Module{Repo: shop.NewRepo(pool), Orders: shop.NewOrders(pool, keys), Settings: settings, Media: ms, Auth: a,
		BaseURL: cfg.BaseURL, AppName: cfg.AppName}
	srv := New(Deps{Cfg: cfg, Log: log, Pool: pool, Auth: a, Media: ms, Privacy: privacy.New(pool, a, q, "Test", log), Shop: mod})
	return &env{t: t, srv: srv, keys: keys, cfg: cfg}
}

// do sends a same-origin browser-like request.
func (e *env) do(method, path string, form url.Values, cookies []*http.Cookie) *http.Response {
	e.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	res, err := e.srv.App.Test(req, fiber.TestConfig{Timeout: 10 * time.Second})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func readBody(res *http.Response) string {
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return string(b)
}

// lastSMSCode decrypts the newest queued SMS and extracts the 6-digit code.
func (e *env) lastSMSCode() string {
	var payload []byte
	err := e.srv.pool.QueryRow(context.Background(),
		"SELECT payload FROM jobs WHERE kind = 'sms.send' ORDER BY id DESC LIMIT 1").Scan(&payload)
	if err != nil {
		e.t.Fatal(err)
	}
	plain, err := e.keys.Decrypt(payload, "jobs.payload")
	if err != nil {
		e.t.Fatal(err)
	}
	var m notify.SMS
	_ = json.Unmarshal([]byte(plain), &m)
	code := regexp.MustCompile(`\b\d{6}\b`).FindString(m.Body)
	if code == "" {
		e.t.Fatal("no code in sms")
	}
	return code
}

// loginPhone signs a customer in with mobile + OTP and returns the session cookies.
func (e *env) loginPhone(phone string) []*http.Cookie {
	e.t.Helper()
	if res := e.do("POST", "/login", url.Values{"phone": {phone}}, nil); res.StatusCode != 422 {
		e.t.Fatalf("missing 18+ confirmation should be 422, got %d", res.StatusCode)
	}
	if res := e.do("POST", "/login", url.Values{"phone": {phone}, "adult": {"on"}}, nil); res.StatusCode != 200 {
		e.t.Fatalf("login start: %d", res.StatusCode)
	}
	if res := e.do("POST", "/login/verify", url.Values{"phone": {phone}, "code": {"000000"}}, nil); res.StatusCode != 422 {
		e.t.Fatalf("wrong code should be 422, got %d", res.StatusCode)
	}
	res := e.do("POST", "/login/verify", url.Values{"phone": {phone}, "code": {e.lastSMSCode()}}, nil)
	if res.StatusCode != http.StatusSeeOther {
		e.t.Fatalf("verify: %d", res.StatusCode)
	}
	return res.Cookies()
}

func TestSecurityHeadersAndSEO(t *testing.T) {
	e := setup(t)
	res := e.do("GET", "/", nil, nil)
	if res.StatusCode != 200 {
		t.Fatalf("home: %d", res.StatusCode)
	}
	csp := res.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("weak CSP: %s", csp)
	}
	if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing security headers")
	}
	html := readBody(res)
	if !strings.Contains(html, `<link rel="canonical"`) || !strings.Contains(html, "application/ld+json") {
		t.Fatal("home must have canonical + JSON-LD")
	}
	for _, p := range []string{"/robots.txt", "/sitemap.xml", "/llms.txt", "/.well-known/security.txt", "/categories", "/help", "/about"} {
		if r := e.do("GET", p, nil, nil); r.StatusCode != 200 {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
}

func TestLanguageSwitch(t *testing.T) {
	e := setup(t)
	res := e.do("GET", "/lang/hi?next=/help", nil, nil)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/help" {
		t.Fatalf("lang switch: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	body := readBody(e.do("GET", "/help", nil, res.Cookies()))
	if !strings.Contains(body, `lang="hi"`) || !strings.Contains(body, "किसानों के लिए मुफ़्त मदद") {
		t.Fatal("help page should be in Hindi")
	}
	if r := e.do("GET", "/lang/xx", nil, nil); r.StatusCode != 404 {
		t.Fatalf("unknown language should 404, got %d", r.StatusCode)
	}
	if r := e.do("GET", "/lang/mr?next=//evil.example", nil, nil); r.Header.Get("Location") != "/" {
		t.Fatalf("open redirect: %s", r.Header.Get("Location"))
	}
}

func TestCrossOriginPostIsBlocked(t *testing.T) {
	e := setup(t)
	req := httptest.NewRequest("POST", "/login", strings.NewReader("phone=9876543210"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://evil.example")
	res, _ := e.srv.App.Test(req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site POST must be rejected, got %d", res.StatusCode)
	}
}

func TestProtectedRouteRedirects(t *testing.T) {
	e := setup(t)
	res := e.do("GET", "/checkout", nil, nil)
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/login?next=") {
		t.Fatalf("checkout: got %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res = e.do("GET", "/admin/products", nil, nil)
	if res.StatusCode != http.StatusSeeOther || !strings.HasPrefix(res.Header.Get("Location"), "/admin/login") {
		t.Fatalf("admin: got %d %s", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestShopJourney(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tag := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(security.RandomToken(6)))

	// 1. admin signs in with username + password
	user := "it" + tag
	if err := e.srv.auth.EnsureAdmin(ctx, user, "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	if res := e.do("POST", "/admin/login", url.Values{"username": {user}, "password": {"wrong-password!"}}, nil); res.StatusCode != 422 {
		t.Fatalf("bad admin password should be 422, got %d", res.StatusCode)
	}
	res := e.do("POST", "/admin/login", url.Values{"username": {user}, "password": {"correct-horse-battery"}}, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("admin login: %d", res.StatusCode)
	}
	admin := res.Cookies()

	// 2. taxonomy: brand, category, subcategory (+ a second set as replacement targets)
	mk := func(table string, form url.Values) string {
		t.Helper()
		if r := e.do("POST", "/admin/t/"+table, form, admin); r.StatusCode != http.StatusSeeOther {
			t.Fatalf("create %s: %d %.300s", table, r.StatusCode, readBody(r))
		}
		var id string
		_ = e.srv.pool.QueryRow(ctx, "SELECT id FROM "+table+" WHERE name = $1", form.Get("name")).Scan(&id)
		return id
	}
	brand := mk("brands", url.Values{"name": {"Brand " + tag}})
	brand2 := mk("brands", url.Values{"name": {"Other brand " + tag}})
	cat := mk("categories", url.Values{"name": {"Cat " + tag}})
	sub := mk("subcategories", url.Values{"name": {"Sub " + tag}, "category_id": {cat}})
	cat2 := mk("categories", url.Values{"name": {"Cat2 " + tag}})
	sub2 := mk("subcategories", url.Values{"name": {"Sub2 " + tag}, "category_id": {cat2}})

	bad := url.Values{"brand_id": {brand}, "category_id": {cat}, "subcategory_id": {sub2}, "name": {"x"}, "price": {"10"}, "unit": {"1"}}
	if r := e.do("POST", "/admin/products", bad, admin); r.StatusCode != 422 {
		t.Fatalf("subcategory of another category should be 422, got %d", r.StatusCode)
	}
	pname := "Clutch plate " + tag
	prod := url.Values{"brand_id": {brand}, "category_id": {cat}, "subcategory_id": {sub}, "name": {pname}, "price": {"1,250"},
		"original": {"1500"}, "unit": {"1"}, "description": {"• heavy duty"}, "active": {"on"}, "stock_status": {"low"}, "stock_qty": {"2"}}
	if r := e.do("POST", "/admin/products", prod, admin); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("create product: %d %.300s", r.StatusCode, readBody(r))
	}
	var pid string
	_ = e.srv.pool.QueryRow(ctx, "SELECT id FROM products WHERE name = $1", pname).Scan(&pid)

	// 3. public: search, brand page, product page – prices visible, stock never
	if body := readBody(e.do("GET", "/products?q="+url.QueryEscape("clutch "+tag), nil, nil)); !strings.Contains(body, pname) {
		t.Fatal("search should find the product")
	}
	if body := readBody(e.do("GET", "/brand/"+brand+"?sort=high", nil, nil)); !strings.Contains(body, pname) {
		t.Fatal("brand page should list the product")
	}
	if body := readBody(e.do("GET", "/sub/"+sub+"?brand="+brand, nil, nil)); !strings.Contains(body, pname) {
		t.Fatal("subcategory page with brand filter should list the product")
	}
	page := readBody(e.do("GET", "/p/"+pid, nil, nil))
	if !strings.Contains(page, "₹1,250") || !strings.Contains(page, "₹1,500") || strings.Contains(page, "Low stock") {
		t.Fatal("product page must show price + MRP and hide inventory")
	}
	if r := e.do("GET", "/products?brand=not-a-uuid", nil, nil); r.StatusCode != 200 {
		t.Fatalf("bad filter must be ignored, got %d", r.StatusCode)
	}

	// 4. anonymous callback request, cart cookie
	if r := e.do("POST", "/callback", url.Values{"name": {"Ram"}, "phone": {"98765 43210"}, "topic": {"fit"}, "time": {"evening"}, "product_id": {pid}}, nil); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback: %d", r.StatusCode)
	}
	if r := e.do("POST", "/callback", url.Values{"name": {"Ram"}, "phone": {"123"}, "topic": {"fit"}, "time": {"now"}}, nil); r.StatusCode != 422 {
		t.Fatalf("bad callback phone should be 422, got %d", r.StatusCode)
	}
	cr := e.do("POST", "/cart", url.Values{"product_id": {pid}, "qty": {"3"}, "mode": {"add"}}, nil)
	if cr.StatusCode != http.StatusSeeOther {
		t.Fatalf("add to cart: %d", cr.StatusCode)
	}
	if body := readBody(e.do("GET", "/cart", nil, cr.Cookies())); !strings.Contains(body, "₹3,750") {
		t.Fatal("cart should show 3 × ₹1,250")
	}

	// 5. customer: mobile OTP → checkout → order visible to them and to the admin
	phone := "9" + fmt.Sprintf("%09d", time.Now().UnixNano()%1_000_000_000)
	cust := e.loginPhone(phone)
	if r := e.do("POST", "/checkout", url.Values{"buy": {pid}, "qty": {"2"}, "name": {""}, "address": {""}}, cust); r.StatusCode != 422 {
		t.Fatalf("empty name/address should be 422, got %d", r.StatusCode)
	}
	r := e.do("POST", "/checkout", url.Values{"buy": {pid}, "qty": {"2"}, "name": {"Suresh " + tag}, "address": {"Malegaon, Baramati"}}, cust)
	if r.StatusCode != http.StatusSeeOther || !strings.HasPrefix(r.Header.Get("Location"), "/orders/") {
		t.Fatalf("checkout: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	oid := strings.TrimPrefix(r.Header.Get("Location"), "/orders/")
	if body := readBody(e.do("GET", "/orders/"+oid, nil, cust)); !strings.Contains(body, "₹2,500") {
		t.Fatal("order page should show the total")
	}
	var enc []byte
	_ = e.srv.pool.QueryRow(ctx, "SELECT name_enc FROM orders WHERE id = $1", oid).Scan(&enc)
	if strings.Contains(string(enc), "Suresh") {
		t.Fatal("order name stored in plain text")
	}
	if body := readBody(e.do("GET", "/admin/orders/"+oid, nil, admin)); !strings.Contains(body, "Suresh "+tag) || !strings.Contains(body, "+91"+phone) {
		t.Fatal("admin should see customer name and phone")
	}
	if r := e.do("GET", "/admin/orders", nil, cust); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("customer must not reach admin, got %d", r.StatusCode)
	}
	other := e.loginPhone("8" + phone[1:])
	if r := e.do("GET", "/orders/"+oid, nil, other); r.StatusCode != 404 {
		t.Fatalf("other customer must get 404, got %d", r.StatusCode)
	}
	if r := e.do("POST", "/admin/orders/"+oid, url.Values{"status": {"confirmed"}, "admin_note": {"agreed 2400"}}, admin); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("order update: %d", r.StatusCode)
	}

	// 6. deleting a brand / category that has products requires a replacement first
	if r := e.do("POST", "/admin/t/brands/"+brand+"/delete", url.Values{}, admin); r.StatusCode != 422 {
		t.Fatalf("delete without replacement should be 422, got %d", r.StatusCode)
	}
	if r := e.do("POST", "/admin/t/brands/"+brand+"/delete", url.Values{"replace": {brand2}}, admin); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete brand: %d", r.StatusCode)
	}
	if r := e.do("POST", "/admin/t/categories/"+cat+"/delete", url.Values{"replace": {cat2}, "replace_sub": {sub}}, admin); r.StatusCode != 422 {
		t.Fatalf("replacement subcategory of another category must be rejected, got %d", r.StatusCode)
	}
	if r := e.do("POST", "/admin/t/categories/"+cat+"/delete", url.Values{"replace": {cat2}, "replace_sub": {sub2}}, admin); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete category: %d", r.StatusCode)
	}
	var b, c, sc string
	_ = e.srv.pool.QueryRow(ctx, "SELECT brand_id, category_id, subcategory_id FROM products WHERE id = $1", pid).Scan(&b, &c, &sc)
	if b != brand2 || c != cat2 || sc != sub2 {
		t.Fatal("products must move to the replacements")
	}

	// 7. data export + erasure
	exp := readBody(e.do("GET", "/account/export", nil, cust))
	if !strings.Contains(exp, "Suresh "+tag) {
		t.Fatalf("export should contain the order: %.200s", exp)
	}
	if r := e.do("POST", "/account/delete", url.Values{"confirm": {"DELETE"}}, cust); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete account: %d", r.StatusCode)
	}
	var n int
	_ = e.srv.pool.QueryRow(ctx, "SELECT count(*) FROM orders WHERE id = $1", oid).Scan(&n)
	if n != 0 {
		t.Fatal("orders must be deleted with the account")
	}
}
