# Hosting: Cloud Run + Neon + Cloudflare R2 (lowest cost, India)

```
Browser ─HTTPS─> Cloudflare (DNS, CDN, WAF, TLS) ─HTTPS─> Cloud Run "shop" (Go binary, scales to 0)
                      │                                        ├─> Neon Postgres 18 (scales to 0)
                      └── media.example.in ──> R2 bucket <──────┘  (product photos, served by Cloudflare)
```

| Piece | Service | Expected cost for a small shop (check current prices) |
|---|---|---|
| App server | Google Cloud Run, `asia-southeast1` (Singapore), request-based billing, 0–2 instances | ₹0 inside the free tier (2 M requests, 180k vCPU-s, 360k GiB-s / month) |
| Build + image | Cloud Build + Artifact Registry | ₹0 (free build minutes, 0.5 GB images – a cleanup policy keeps it small) |
| Secrets | Secret Manager (8 secrets) | ≈ ₹15–20 / month (6 secret versions free) |
| Database | Neon Free, Postgres 18, Singapore | ₹0 (0.5 GB storage, compute scales to zero) |
| Photos | Cloudflare R2 + custom domain | ₹0 up to 10 GB, no egress fees |
| DNS, CDN, TLS, WAF | Cloudflare Free | ₹0 |
| Backups | GitHub Actions → private R2 bucket (`.github/workflows/backup.yml`) | ₹0 |
| SMS OTP | MSG91 after DLT approval (`docs/msg91.md`) | ~₹0.2–0.3 per SMS + DLT registration |

Why Singapore for both: Cloud Run custom-domain mapping is not offered in Mumbai (`asia-south1`), and the
app must sit in the **same region as the database** (every page runs several queries). Singapore is ~40–60 ms
from India; Cloudflare serves photos and static files from Indian edge locations anyway.
If Neon offers Mumbai and you prefer it, put Cloud Run in Mumbai too and use the Cloudflare Worker
option in D3 instead of domain mapping.

Things the code already does for this setup: `SERVERLESS=true` (SMS, email and photo compression run inside
the request because Cloud Run pauses CPU between requests), `DB_MIN_CONNS=0` (Neon can suspend), Postgres 18
check at start, refuses Neon "-pooler" URLs, refuses `STORAGE_DRIVER=local` in production (Cloud Run disks are
wiped), `ORIGIN_SECRET` (only Cloudflare may reach the app; real visitor IP from `CF-Connecting-IP`).

---

## A. Cloudflare R2 (photos)

1. Cloudflare dashboard → **R2 Object Storage** → enable R2 (the free plan needs a card on file; you are not
   charged within the free limits).
2. **Create bucket** → name `shop-media`, location: *Automatic* or hint **Asia-Pacific (APAC)**, storage class
   *Standard*.
3. Bucket → **Settings → Custom Domains → Connect domain** → `media.example.in` (your domain). Cloudflare
   creates the DNS record and the certificate. Leave **r2.dev public access disabled**.
4. Bucket → Settings → **Object lifecycle rules**: add "Abort incomplete multipart uploads after 1 day".
5. R2 overview → **Manage R2 API Tokens → Create API token**:
   permission **Object Read & Write**, **apply to specific bucket only: `shop-media`**, TTL forever.
   Copy the **Access Key ID**, **Secret Access Key** and the **S3 endpoint**
   `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`. The secret is shown only once.
6. Backups bucket: create a second bucket `shop-backups` (**no** custom domain, private). Lifecycle rule:
   delete objects after 35 days. Create a second API token, Object Read & Write, only on `shop-backups`.
7. Caching for photos: **Caching → Cache Rules → Create rule**: hostname equals `media.example.in` →
   *Eligible for cache*, Edge TTL "Respect origin" (the app uploads with `Cache-Control: immutable, 1 year`).

Values for later: `S3_ENDPOINT`, `S3_BUCKET=shop-media`, `S3_ACCESS_KEY`, secret `S3_SECRET_KEY`,
`S3_PUBLIC_URL=https://media.example.in`.

## B. Neon (database)

1. Sign up at neon.tech → **New project**: name `shop`, **Postgres version 18** (required – the app uses
   `uuidv7()` and refuses older versions), cloud **AWS**, region **Asia Pacific (Singapore)**.
2. Project → **Connect**: role `neondb_owner`, database `neondb`, **turn "Connection pooling" OFF** and copy the
   string. The host must NOT contain `-pooler`. It looks like
   `postgresql://neondb_owner:xxxx@ep-name-123456.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require`.
   Why direct: the app keeps ≤ 5 connections per instance and uses session features (migration lock).
3. Branches → `production` → Compute: keep **0.25 CU**, **scale to zero after 5 minutes** (free-plan default).
   This is what keeps Neon free: when nobody visits, Cloud Run scales to zero, the app's idle connections close
   after 2 minutes, then Neon suspends. The first visitor after a quiet period waits ~1 s extra.
4. Nothing else to create: tables are created automatically by migrations when the app starts.
5. Optional: Neon → Settings → **Protected branches** / **IP allow** are paid features; security here comes from
   the long generated password + TLS (`sslmode=require`) + keeping the URL only in Secret Manager.

## C. Google Cloud Run (server)

Run these from **Git Bash** (or WSL) on your PC, inside the project folder.

### C1. One-time project setup
1. console.cloud.google.com → create project (e.g. `kisanyantra-prod`) → **Billing**: link a billing account
   (needed even for the free tier). **Billing → Budgets & alerts**: budget ₹500/month, alerts at 50/90/100%.
2. Install the gcloud CLI (cloud.google.com/sdk), then:
   ```bash
   gcloud auth login
   gcloud config set project kisanyantra-prod
   gcloud config set run/region asia-southeast1
   gcloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com
   ```
3. Image repository with automatic cleanup (stays inside the free 0.5 GB):
   ```bash
   gcloud artifacts repositories create app --repository-format=docker --location=asia-southeast1
   cat > /tmp/cleanup.json <<'EOF'
   [{"name":"keep-3","action":{"type":"Keep"},"mostRecentVersions":{"keepCount":3}},
    {"name":"delete-rest","action":{"type":"Delete"},"condition":{"tagState":"any"}}]
   EOF
   gcloud artifacts repositories set-cleanup-policies app --location=asia-southeast1 --policy=/tmp/cleanup.json --no-dry-run
   ```
4. A dedicated, minimal-permission identity for the running app:
   ```bash
   P=$(gcloud config get-value project); N=$(gcloud projects describe $P --format='value(projectNumber)')
   gcloud iam service-accounts create shop-run --display-name="shop Cloud Run runtime"
   gcloud projects add-iam-policy-binding $P --member="serviceAccount:shop-run@$P.iam.gserviceaccount.com" --role=roles/secretmanager.secretAccessor
   # let Cloud Build deploy (new projects build as the Compute default service account)
   B="serviceAccount:$N-compute@developer.gserviceaccount.com"
   for r in roles/run.admin roles/artifactregistry.writer roles/logging.logWriter roles/storage.admin; do
     gcloud projects add-iam-policy-binding $P --member="$B" --role=$r; done
   gcloud iam service-accounts add-iam-policy-binding shop-run@$P.iam.gserviceaccount.com --member="$B" --role=roles/iam.serviceAccountUser
   ```

### C2. Secrets (never in files, never in git)
```bash
go run ./cmd/app keygen            # prints JWT_SECRET, BLIND_INDEX_KEY, ENCRYPTION_KEYS
openssl rand -hex 32               # ORIGIN_SECRET (also pasted into Cloudflare in D4)
put() { printf '%s' "$2" | gcloud secrets create "$1" --replication-policy=automatic --data-file=-; }
put DATABASE_URL   'postgresql://neondb_owner:...@ep-...ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require'
put JWT_SECRET     '...'
put BLIND_INDEX_KEY '...'
put ENCRYPTION_KEYS 'v1:...'
put S3_SECRET_KEY  '...R2 secret access key...'
put ORIGIN_SECRET  '...64 hex chars...'
put ADMIN_PASSWORD '...at least 10 characters, unique...'
put MSG91_AUTH_KEY 'not-set-yet'      # placeholder until MSG91 is live (docs/msg91.md)
```
**Store `ENCRYPTION_KEYS` and `BLIND_INDEX_KEY` in your password manager too.** If they are lost, every
encrypted phone number / name / address in the database is lost with them. They are not in Neon backups.
To change a secret later: `printf '%s' 'new' | gcloud secrets versions add NAME --data-file=-` then `make deploy`.

### C3. Settings and first deploy
1. Copy `deploy/cloudrun.env.yaml` to `deploy/cloudrun.env.prod.yaml` (git-ignored, so account IDs and
   emails never reach a public repo; Cloud Build still uploads it) and edit the copy: your domain in `BASE_URL`, `ORG_EMAIL`, `MAIL_FROM`; R2 `S3_ENDPOINT`,
   `S3_ACCESS_KEY`, `S3_PUBLIC_URL`. (No secrets in this file.)
2. Deploy (≈ 3–5 min): `make deploy` – or without make:
   `gcloud builds submit --config cloudbuild.yaml --substitutions=_REGION=asia-southeast1`
3. The command prints a URL `https://shop-xxxx.a.run.app`. Check `https://shop-xxxx.a.run.app/health` → `ok` (not `/healthz`: Cloud Run reserves paths ending in `z`).
   No URL printed? `gcloud run services describe shop --region asia-southeast1 --format='value(status.url)'`.
   Every other path answers **403** – correct: `ORIGIN_SECRET` only lets Cloudflare in. Finish part D to see
   the site.
4. Logs: `make logs-prod` or Console → Cloud Run → shop → Logs. Migrations run automatically on start; the admin
   user `admin` is created from `ADMIN_PASSWORD`.

Cost guard rails in `cloudbuild.yaml`: `--min-instances=0`, `--max-instances=2`, `--cpu-throttling`
(request-based billing). Do **not** switch to "CPU always allocated" – that bills the whole time an instance
is up, ≈ ₹3,000+/month.

## D. Domain on Cloudflare, with every security setting

### D1. Verify the domain for Google (once)
```bash
gcloud domains verify example.in   # opens Search Console: choose "Other" DNS provider, copy the TXT record
```
Cloudflare → DNS → add that **TXT** record on `@` → back in Search Console click *Verify*.

### D2. Map the domain to Cloud Run
```bash
gcloud beta run domain-mappings create --service shop --domain example.in --region asia-southeast1
gcloud beta run domain-mappings describe --domain example.in --region asia-southeast1   # shows the DNS records
```
Cloudflare → DNS: add exactly the records it lists for `example.in` (4 × A and 4 × AAAA,
`216.239.3x.21` / `2001:4860:4802:3x::15`) with the **cloud GREY (DNS only)**. Add `www` as
**CNAME → example.in**, proxied (orange). Wait until `describe` shows the certificate is ready
(15 min – a few hours).

### D3. Turn on the Cloudflare proxy
When the certificate is ready, switch the A/AAAA records to **Proxied (orange)**.
(Alternative if you ever use a region without domain mapping: a free Cloudflare Worker that `fetch()`es the
`run.app` URL; ask before switching.)

### D4. Security settings (Cloudflare dashboard → your domain)
- **SSL/TLS → Overview: Full (strict).** Never "Flexible".
- **SSL/TLS → Edge Certificates**: Minimum TLS **1.2**, TLS 1.3 **on**, Automatic HTTPS Rewrites **on**,
  "Always Use HTTPS" **off** (D4 redirect rule below does it, but leaves Google's certificate renewal path
  alone). Do not enable Cloudflare's HSTS: the app already sends `Strict-Transport-Security` with preload.
- **Rules → Redirect Rules** (free: 10):
  1. *HTTP → HTTPS*: `(not ssl and not starts_with(http.request.uri.path, "/.well-known/acme-challenge/"))`
     → dynamic redirect `concat("https://", http.host, http.request.uri.path)`, 301, preserve query string.
  2. *www → apex*: hostname equals `www.example.in` → `concat("https://example.in", http.request.uri.path)`, 301,
     preserve query string.
- **Rules → Transform Rules → Modify Request Header → Create**: name "origin secret", all incoming requests,
  **Set static** header `X-Origin-Secret` = the `ORIGIN_SECRET` value. Without it the site answers 403. With it,
  nobody can skip Cloudflare's WAF by calling the `run.app` URL directly.
- **Security → WAF → Custom rules** (free: 5):
  1. Admin only from India: `(starts_with(http.request.uri.path, "/admin") and ip.src.country ne "IN")` → **Block**.
  2. Block junk methods: `(not http.request.method in {"GET" "HEAD" "POST"})` → Block.
- **Security → WAF → Rate limiting rules** (free: 1): `http.request.uri.path in {"/login" "/login/verify" "/admin/login"}`
  and method POST → 10 requests / 10 s per IP → Block 10 s. (The app has its own limits too.)
- **Security → Settings**: Security level *Medium*, Browser Integrity Check **on**,
  **Block AI training bots: on** (matches the app's `AI_CRAWLERS=search-only`: answer engines yes, training no).
  Leave Bot Fight Mode **off** at first: it can block Google's certificate renewal and uptime monitors.
- **DNS → Settings → DNSSEC: enable** (one click for domains bought on Cloudflare).
- **Email spoofing protection** (if the domain does not send email yet), DNS → TXT:
  `@` → `v=spf1 -all` and `_dmarc` → `v=DMARC1; p=reject; adkim=s; aspf=s`. Change these when you add an email
  provider.
- **Speed → Optimization**: Brotli on (default). Do **not** enable Rocket Loader (breaks the strict CSP) or
  "Email Address Obfuscation" (injects inline scripts → CSP errors). Scrape Shield → turn both off.
- **Caching → Configuration**: Browser Cache TTL "Respect existing headers".

### D5. Check
- `https://example.in` loads, padlock OK; `http://example.in` and `https://www.example.in` redirect.
- `https://shop-xxxx.a.run.app/` → 403 (bypass blocked).
- securityheaders.com and ssllabs.com/ssltest → A / A+.
- Free uptime monitor (UptimeRobot / Better Stack) on `https://example.in/health` every 5 minutes is fine
  (keeps nothing awake: `/health` touches no database).

## Backups and restore
- Add the repository secrets listed at the top of `.github/workflows/backup.yml`; run it once by hand
  (Actions → backup → Run workflow) and check the file appears in `shop-backups`.
- Neon also has its own short point-in-time restore window (Neon → Branches → Restore).
- Restore a dump into a new Neon branch:
  `openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 -pass env:BACKUP_PASSPHRASE -in db-....dump.enc | pg_restore --no-owner -d "$NEW_BRANCH_URL"`.
  **Test this once.** Photos live in R2 (11 nines durability); they are not in the dump.

## Day-to-day
```bash
make deploy                    # ship a new version (zero downtime, old revision keeps serving until ready)
make logs-prod                 # live logs
gcloud run revisions list --service shop                         # versions
gcloud run services update-traffic shop --to-revisions=REV=100   # instant rollback
```
Scaling later: raise `--max-instances` (and Neon compute) – the app is stateless. Rate limits are per instance;
Cloudflare's rate-limit rule covers you across instances.
