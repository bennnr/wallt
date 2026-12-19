# wallt architecture

## Goal

Daily, low-friction money logging that replaces opening a spreadsheet tab every
day. Input from web, Telegram text, or a bank-mutation screenshot. Every
automated entry lands in a **reviewable draft** before it becomes a transaction,
so a wrong category or amount can be corrected or rolled back.

## Services

| Service | Image / build | Responsibility | Internal endpoint |
| --- | --- | --- | --- |
| `api` | `server/Dockerfile` | Auth, SQLite, all business logic, LLM/image interpretation, drafts, reports, uploads | `http://api:8080` |
| `web` | `web/Dockerfile` (nginx) | React SPA + reverse proxy for `/api`, `/uploads` | `http://web:8080` |
| `bot` | `bot/Dockerfile` | Telegram long polling, command/callback UX | no inbound port |
| `cloudflared` | `deploy/cloudflared` (official binary, Alpine) | Public tunnel for `wallt.example.com` | outbound only |
| `backup` (profile `ops`) | `alpine` | `sqlite3 .backup` snapshots to a volume | no port |
| `trivy` (profile `scan`) | `aquasec/trivy` | Image/SBOM vulnerability scanning | no port |

Only `web` is published on the host, at `127.0.0.1:8088:80`, for diagnostics and
for a host-run cloudflared fallback. The Cloudflare container targets
`http://web:8080` over the compose network. Public traffic never needs a host
firewall port.

## Data flow

```
Browser ──HTTPS──> Cloudflare edge ──tunnel──> cloudflared ──> web:8080
                                                        ├── static SPA
                                                        └── /api/* ──> api:8080 ──> SQLite (/data/wallt.db)
Telegram ──long poll──> bot ──X-Bot-Token──> api:8080 ──> LLM (text/vision)
                                                     └──> drafts ──> user review ──> transactions
```

The bot is deliberately thin: parsing, category resolution, draft storage and
approval all live in the API. That keeps the bot restartable and lets the web
review the same draft.

## Storage choice

**SQLite (WAL)** is the primary store.

- Single file + WAL + SHM, easy to copy between environments.
- Pure-Go driver (`modernc.org/sqlite`) means no cgo and a small static image.
- `PRAGMA journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`.
- `GET /api/export` returns portable JSON; `GET /api/backup` streams a consistent
  SQLite backup (uses `VACUUM INTO`); the `backup` profile keeps daily copies.

Alternatives considered:

- **chDB** (embedded ClickHouse) is optimized for analytical scans and is a
  Python/C++ library; Go integration is awkward and the operational model is
  heavier than this single-user workload. Not used.
- **DuckDB** is excellent for analytics but its Go driver needs cgo and it is not
  a natural fit for frequent small OLTP writes.
- **Postgres** is robust but adds a second stateful service and makes "move the
  data to another env" harder than copying one file.

The schema is deliberately portable (TEXT dates, integer money, no SQLite-only
types), so a later move to Postgres is a straightforward migration.

## Domain model

- `accounts` — bank / e-wallet / cash / savings. The UI reports **monthly
  income, monthly expense and monthly net per account**. Lifetime balance and
  opening balance are legacy API fields and are not shown in the app; no
  previous-month balance is carried into the monthly view.
- `categories` — expense/income/saving, seeded from the workbook, with group and
  description. User can add, rename, archive.
- `transactions` — one row per movement. `type` is `expense`, `income`,
  `transfer`, `saving`, or `bill`. Transfers use `account_id` -> `to_account_id`
  and are excluded from income/expense totals.
- `day_notes` — the spreadsheet's free-text per-day notes.
- `budgets` — per month + category.
- `bills` + `bill_payments` — recurring monthly bills; paying a bill creates a
  transaction and a payment record (idempotent per month).
- `allocation_rules` — percent or fixed splits of income into target accounts
  (e.g. 20% savings, 10% emergency). Preview then apply creates transfers, so
  "pembagian" is one click instead of manual.
- `drafts` + `draft_rows` — pending OCR/LLM entries with confidence, per-row
  category/date edits, approve, reject, and batch rollback.
- `attachments` — bills/screenshots stored under `/data/uploads`, random names,
  MIME allow-list, max 10 MB.
- `telegram_links` / `link_codes` — join a Telegram chat to the owner account
  with a short-lived code generated in Settings.
- `audit_log` — create/update/delete/approve/rollback events.

## Import from the spreadsheet

`tools/extract_excel.py` reads July–October sheets, 7-day blocks (rows 3/16/29/
42/55), category grid, TOTAL row and note row. It emits `seed/ledger.json`:

- 348 transactions (daily category totals, income, savings, paid bills)
- 58 day notes
- category definitions and descriptions
- latest-month recurring bills

The API embeds this file and imports it **only when the database has no
transactions and `SEED_ON_EMPTY=true`**, inside one transaction, tagged
`source=import`. The live deployment has this disabled after the history was
cleared; historical totals remain available in the pre-reset backup.

## Monthly cashflow (no carry-over)

- Dashboard headline is monthly: income, expense, bills, saving and
  `net = income − expense − bills − saving`.
- Accounts show `month_income`, `month_expense` and `month_net`; transfers and
  savings movements are excluded so the figures stay income/outcome only.
- There is no liquid/total-balance card and no previous-month carry-over in the
  UI. Existing lifetime balance fields remain only for API compatibility.
- Allocation rules are evaluated on income. Preview returns lines
  `{rule, target_account, amount}`; apply creates transfer transactions in one
  batch, with the source account recorded.
- Bills are reserved in the "safe to spend" figure for the current month:
  `income − bills_unpaid − savings_target − expenses`.

## Security model

- Single-owner deployment with one bootstrap admin (env), bcrypt hash.
- Stateless JWT in an `HttpOnly`, `SameSite=Lax`, `Secure`-when-HTTPS cookie.
  Login and bot-link endpoints are rate limited.
- Telegram: `/link CODE` binds a chat; only linked chats are accepted. The bot
  authenticates to the API with a separate service token; a leaked bot token
  cannot read the DB directly.
- Uploads: extension + magic-byte check, random filenames, no execution,
  `X-Content-Type-Options: nosniff`, served from a separate path.
- SQL: only parameterized queries; all inputs validated and bounded.
- Container images: distroless/static Go binaries, non-root user, read-only root
  filesystem where possible, `no-new-privileges`, dropped capabilities.

## Multi-agent delivery

Work is split by directory ownership so agents can run in parallel:

- backend agent: `server/**`
- frontend agent: `web/**`
- bot agent: `bot/**`
- infra agent: `deploy/**`, `scripts/**`, root compose/README
- QA/integration: build images, run tests, Trivy, smoke test, fix integration
  drift against `docs/API.md`.

Integration is done by the main agent against the contract, then the whole stack
is scanned and smoke-tested.
