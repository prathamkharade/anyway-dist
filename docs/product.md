# Product spec – KisanYantra (agri machinery & spare parts distributor)

**Pitch:** A "call-first" storefront: farmers browse machinery and spare parts in their own language, and every
page makes it easy, safe and free to *talk to the owner* – ordering online is a bonus, the phone call is the goal.

**Market / law:** India · prices in ₹ (stored as paise) · DPDP Act 2023 · adults only (18+) · no online payment
(orders are *requests*, confirmed and paid offline by phone/UPI/cash).

## Roles
| Role | How they sign in | Can do |
|---|---|---|
| Visitor | – | browse, search, cart (cookie), call/WhatsApp, request a callback |
| Customer | mobile number + SMS OTP (sign-up = sign-in) | place order requests, see own orders, edit name/address, export/delete data |
| Admin (owner/staff) | username + password at `/admin/login` | everything below; English-only UI |

## Resources
| Resource | Fields | Visible to |
|---|---|---|
| Brand | name, name_hi, name_mr (optional), photo | public |
| Category | name (+hi/mr), photo | public |
| Subcategory | category, name (+hi/mr), photo | public |
| Product | brand, category, subcategory (must belong to category), photos[] (≥0, first = cover), name (≤300), price, original price (optional, shown struck-through), unit (≥1, "pack of N"), description (free text, paragraphs/bullets) , active | public (active only) |
| Inventory (on product) | stock status (in_stock / low / out_of_stock / on_order), qty, internal note | admin only |
| Order request | customer, items (name/price snapshot), total, name, address, note, status (new → called → confirmed → dispatched → delivered / cancelled), admin note | customer (own) + admin |
| Callback request | name, phone, topic (price / fit / subsidy / repair / other), preferred time, product, status | admin |
| Site settings | owner name & photo, call phone, WhatsApp, email, address, map link, opening hours, years in business, farmers served, socials, about text (en/hi/mr) | public (contact) / admin edit |

## The "call-first" design (psychology, non-intrusive)
No pop-ups, no fake timers, no fake scarcity. Instead:
- **Person, not shop:** owner name/photo, years, farmers served, "I personally pick up" (authority + liking).
- **Free advice first:** "Not sure which part fits? Call or send a photo on WhatsApp – free, no need to buy" (reciprocity, removes fear of wrong part).
- **Price curiosity:** every price shows "Best price on call – bulk & old-customer discounts" (stock is never shown → "call to check availability").
- **Choice of channel:** Call · WhatsApp (pre-filled product message) · Request callback at *preferred time* (commitment).
- **Live availability:** "Available now – call" vs "Back at 9:00" from opening hours (urgency that is true).
- **Order = conversation:** order confirmation says "{owner} will call you within 2 hours", and admin sees call/WhatsApp buttons on every order.
- **Traffic:** WhatsApp share button on each product, help pages (subsidy, fitting, seasonal check), Hindi/Marathi UI, JSON-LD (Product, LocalBusiness, FAQ), sitemap, printable QR poster for the shop counter.

## Language decision
UI chrome, buttons, journey pages and help pages are translated (en / hi / mr) from in-code dictionaries – zero cost
at runtime. Catalogue names get optional hi/mr fields only for brands/categories/subcategories (short, browsed most);
product names/descriptions stay as typed (part numbers do not translate). Admin panel is English only.

## Pages
| URL | Access | Indexed |
|---|---|---|
| `/` home · `/categories` · `/categories/brands` · `/categories/:id` · `/products` · `/brand/:id` · `/sub/:id` · `/p/:id` · `/about` · `/help` · legal pages | public | yes |
| `/cart` · `/login` · `/checkout` · `/account` · `/orders/:id` | customer | no |
| `/admin/**` | admin | no |

**Journeys:** search/browse → product → call / WhatsApp / callback **or** add to cart → order → OTP login → name+address → "owner will call you".
Admin: login → dashboard (new orders, callbacks, low stock) → call customer → update status.

## Out of scope v1
Online payment, delivery tracking, multi-warehouse inventory, reviews, translated product descriptions, real-time chat.
