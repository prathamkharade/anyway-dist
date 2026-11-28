# App data map (DPDP Act 2023 India; GDPR-grade handling)

Lawful basis under DPDP: *consent* (s.6) via the sign-in notice, or *legitimate use* (s.7(a)) where the person
voluntarily gives data for a specific purpose (callback request, order). No children (18+ confirmation at sign-in),
no special-category, biometric or payment-card data. No DPIA needed (not a Significant Data Fiduciary).

| Table.field | Class | Basis | Retention | Storage | Access |
|---|---|---|---|---|---|
| users.phone | personal (contact, login id) | consent / contract | until account deletion | `phone_enc` + `phone_bidx` | user, admin |
| users.name | personal | contract (delivery) | until deletion | `name_enc` | user, admin |
| users.address_enc | personal | contract (delivery) | until deletion | encrypted | user, admin |
| users.username | internal (admin login, not a person's data) | – | while staff | plain, unique | admin |
| users.password_hash | security | contract | until changed | argon2id | – |
| orders.name/address/note | personal | contract | 8 years after order (tax/GST books), then anonymised; deleted with account otherwise cascaded | `_enc` | user (own), admin |
| orders.admin_note | personal (may mention person) | legitimate use | as order | `admin_note_enc` | admin |
| orders.total, items | financial-ish (order value) | contract / legal obligation | as order | plain | user, admin |
| callbacks.name, phone | personal | legitimate use (voluntarily given) | 180 days, then deleted by retention job | `_enc` | admin |
| callbacks.topic, preferred_time, product | internal | legitimate use | 180 days | plain | admin |
| products / brands / categories / subcategories / settings | public business data | – | indefinite | plain | public read, admin write |
| products.stock_* | internal business data | – | indefinite | plain | admin only |
| settings.owner_phone/whatsapp/email | business contact (published by owner) | – | indefinite | plain | public |
| cookies `lang`, `cart` | functional, no PII (product ids) | strictly necessary / preference | 1 year / 30 days | cookie | browser |
| otp_codes | security | contract | 1 day | hashed code + encrypted target | – |

Flags: OTP via SMS needs DLT template registration with the SMS provider (India). No analytics, no third-party scripts.
Data exports (`/account/export`) include profile, orders; callbacks linked to the user id are included.
