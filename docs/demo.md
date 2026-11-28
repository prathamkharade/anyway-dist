# Demo accounts & how to try everything

Set `DEMO_MODE=true` in `.env` (never in production). On start the app seeds a demo catalogue
(6 brands, 4 categories, 12 subcategories, 16 products with prices, MRP and stock), shop settings,
one customer with an order, and one callback request.

| Role | Where | Login |
|---|---|---|
| **Admin / owner** | `/admin/login` | username `admin` · password `Admin@12345` |
| **Demo customer** (has an order) | `/login` | mobile `9000000001` · the 6-digit code is **shown on screen** in demo mode |
| **New customer** | `/login` | any 10-digit mobile starting 6–9, e.g. `9876543210` (account is created on first sign-in) |
| **Visitor** | `/` | no login: browse, search, cart, call, WhatsApp, request a callback |

In demo mode with `SMS_PROVIDER=log` no SMS is sent: the code is shown on the login card and printed in the server log.
For real SMS set `SMS_PROVIDER=twilio` (India: register DLT sender ID + template with your provider first) and `DEMO_MODE=false`.

## What to try
**Visitor / customer**
1. First visit → language bar (English / हिन्दी / मराठी). Switch any time from the globe menu.
2. Categories → "Brands" or a category → pick a subcategory (instant search box on each list).
3. Product list: search, sort price low→high / high→low; brand page filters category → subcategory;
   subcategory page filters by the brands of the products shown.
4. Product page: photos, price + struck-through MRP, "Best price on call", Call / WhatsApp (pre-filled message),
   "Request a call back", share on WhatsApp, quantity, Add to cart / Order now.
5. Cart → Place order request → OTP sign-in → name + address → "owner will call you" page → My orders.
6. My orders: edit name/address, download my data, delete account.
7. On a phone: sticky Call / WhatsApp bar at the bottom.

**Admin** (`/admin`)
1. Dashboard: new orders + callback requests to call, low-stock count.
2. Orders: filter by status/date, open one → Call / WhatsApp the customer → set status + private note.
3. Callbacks: call, mark done.
4. Products & stock: search/filter, change stock status / qty / note inline (saves on change), "in open orders" units.
5. New product: brand dropdown with search, category → subcategory (only matching subcategories), multiple photos
   (cover + remove), price, optional MRP, unit ≥ 1, free-text description, visibility, inventory.
6. Brands / Categories / Subcategories: edit shows "N products affected"; delete asks for the replacement first.
7. Settings: owner name + photo, call & WhatsApp numbers, hours (drives "Available now"), socials, About in 3 languages.
8. Poster: printable shop-counter poster with number and website.

## Running on this Windows machine
The kit targets WSL2 + Docker (`docs/setup-windows.md`). Without Docker: install PostgreSQL **18** (the schema uses
`uuidv7()`), create database `app`, set `DATABASE_URL` in `.env`, then:

```
make generate TAILWIND=./bin/tailwindcss.exe
go run ./cmd/app
```
