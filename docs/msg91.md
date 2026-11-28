# SMS OTP in India: DLT (Jio) + MSG91

Until this is done the site runs with `SMS_PROVIDER=log`: nothing is sent, and the customer login page says
"Online sign-in by SMS is coming soon – call or WhatsApp us" with Call / WhatsApp buttons. The admin panel
(username + password) works normally, so you can add products from day one.

The code is ready: `internal/notify/sms.go` → `MSG91` (Flow API v5). Turning it on = two settings + one secret.

## 1. DLT registration (Jio TrueConnect – trueconnect.jio.com)
1. **Principal Entity (PE) registration**: business PAN, GST/registration proof, authorised-signatory letter.
   Fee is paid to Jio (one-time, check the current amount). Approval: a few days. You get a **PE ID** (Entity ID).
2. **Header (Sender ID)**: type *Transactional/Service*, 6 letters, related to the brand, e.g. `KISANY`.
3. **Content template** (type **Service Implicit** – OTPs for non-banks use this; "Transactional" is reserved
   for banks). Category: e.g. *Retail / E-commerce*. Text – copy exactly:

   ```
   {#var#} is your KisanYantra login code. Valid 10 minutes. Do not share it with anyone. - KISANY
   ```
   - If the portal asks for typed variables, use `{#numeric#}` instead of `{#var#}`.
   - If you renamed the shop, change "KisanYantra" – the brand name must appear in the text.
   - Hindi/Marathi templates are possible (Unicode, costs 2–3 SMS units); start with English only.

   After approval you get a **DLT Template ID** (19 digits).
4. Link your telemarketer: add **MSG91 (Walkover Web Solutions)** as your telemarketer / chain partner on the
   portal (MSG91's onboarding page lists their current TM ID). Without this, MSG91 cannot deliver.

## 2. MSG91
1. msg91.com → sign up → complete KYC → **SMS → Sender ID**: add `KISANY` with your PE ID.
2. **SMS → Templates → Create**: paste the same text, replacing the DLT variable with an MSG91 variable named
   `otp`, and fill in the DLT Template ID:
   ```
   ##otp## is your KisanYantra login code. Valid 10 minutes. Do not share it with anyone. - KISANY
   ```
   The variable **must be called `otp`** – the app sends `{"otp": "123456"}`.
   After saving you get the **MSG91 template id** (24 hex characters) – that is `MSG91_TEMPLATE_ID`.
3. **Authkey**: profile menu → *Authkey* → create one, and allow-list nothing (Cloud Run has no fixed IP).
   That is `MSG91_AUTH_KEY`.
4. Recharge a small SMS balance and send a test from the MSG91 panel to your own number.

## 3. Switch the live site on (5 minutes, no code change)
```bash
printf '%s' 'YOUR_AUTHKEY' | gcloud secrets versions add MSG91_AUTH_KEY --data-file=-
```
In `deploy/cloudrun.env.yaml`:
```yaml
SMS_PROVIDER: msg91
MSG91_TEMPLATE_ID: "65f0c0ffee..."     # the MSG91 template id from step 2.2
```
Then `make deploy`. The app refuses to start if `msg91` is selected without both values, so a typo cannot
silently break login. Test: open `/login` on the live site, enter your number, receive the code.

Rollback: set `SMS_PROVIDER: log` again and `make deploy`.

## Notes
- Cost control: the app allows few OTPs per number and per IP (rate limits in `internal/auth` and
  `internal/web`), plus the Cloudflare rate-limit rule on `/login`. Keep a low MSG91 balance and an alert.
- The code and phone number are never logged in production.
- Local testing against real MSG91: put the same three values in your `.env`.
