# wallt API

Go 1.23 HTTP API for wallt. It owns SQLite, authentication, drafts, uploads,
reporting, and the Telegram-facing service API. The response contract lives in
[`../docs/API.md`](../docs/API.md).

## Run with Docker

The image is a multi-stage static build and runs as a non-root user.

```powershell
docker build -t wallt-api:dev X:\project\wallet\server
docker run --rm --name wallt-api `
  -p 8080:8080 `
  -v wallt-data:/data `
  -e JWT_SECRET="replace-with-at-least-32-random-bytes" `
  -e ADMIN_EMAIL="owner@example.com" `
  -e ADMIN_PASSWORD="replace-with-a-strong-password" `
  -e ADMIN_NAME="Owner" `
  -e BOT_API_TOKEN="replace-with-a-service-token" `
  wallt-api:dev
```

`/data` must be writable by UID/GID `10001`. The API listens on `PORT`
(default `8080`), exposes `GET /healthz` and `GET /readyz`, and writes
`/data/wallt.db` plus `/data/uploads`.

The first start creates the owner from `ADMIN_EMAIL`, `ADMIN_PASSWORD`, and
`ADMIN_NAME` only when the `users` table is empty. Later starts never overwrite
the password from the environment.

## Environment

| Variable | Default | Notes |
| --- | --- | --- |
| `PORT` | `8080` | Listen port |
| `DB_PATH` | `/data/wallt.db` | SQLite file |
| `UPLOAD_DIR` | `/data/uploads` | Attachments (10 MB max) |
| `JWT_SECRET` | required | At least 32 bytes |
| `ADMIN_EMAIL` | required | Bootstrap owner email |
| `ADMIN_PASSWORD` | required | At least 8 characters |
| `ADMIN_NAME` | `Owner` | Bootstrap owner name |
| `COOKIE_SECURE` | `auto` | `auto`, `true`, or `false`; auto trusts `X-Forwarded-Proto: https` |
| `PUBLIC_BASE_URL` | `https://wallt.example.com` | Public web base URL |
| `BOT_API_TOKEN` | required | Required `X-Bot-Token` for `/api/bot/*` |
| `BOT_USERNAME` | `wallt_bot` | Telegram deep-link username |
| `LLM_BASE_URL` | – | OpenAI-compatible base, e.g. `https://host/v1` |
| `LLM_API_KEY` | – | Optional bearer key for the LLM endpoint |
| `LLM_MODEL` | `google/gemma-4-26B-A4B-it` | Text extraction model |
| `LLM_VISION_MODEL` | `PaddleOCR-VL` | OCR/vision model |
| `LLM_TIMEOUT` | `60s` | Per LLM request |
| `SEED_ON_EMPTY` | `true` | Import embedded `ledger.json` when transactions are empty |
| `TZ` | `Asia/Jakarta` | Dates and bill status |

Without `LLM_BASE_URL` (or without a reachable LLM), text parsing uses the
deterministic Indonesian rule parser and image uploads use the bot-provided OCR
text or caption. Drafts are never auto-approved.

## Seed import

`internal/seed/ledger.json` is embedded. With `SEED_ON_EMPTY=true`, the API
imports it only when `transactions` is empty, in one DB transaction:

- 348 July–October 2026 transactions, tagged `source=import`
- 58 day notes
- 8 recurring bills and historical `bill_payments`
- no budgets

The import is idempotent; a non-empty transaction table is left untouched.
Monthly totals match the workbook: bill-category transactions use
`type=bill`, so expense totals exclude them exactly as the spreadsheet does.

## Test and verification

Docker is the supported local toolchain on this host:

```powershell
docker run --rm -v "X:\project\wallet\server:/src" -w /src -e GOFLAGS=-mod=mod golang:1.23 sh -c "go mod tidy && go vet ./... && go test ./..."
docker build -t wallt-api:dev X:\project\wallet\server
```

Tests use `httptest` and temporary SQLite files. They cover auth sessions,
account balances and transfers, transaction filters/bulk delete, dashboard
totals (including paid bills and transfer exclusion), budgets, bill pay/unpay
idempotency, allocation preview/apply, draft approve/rollback, seed counts and
monthly totals, LLM JSON parsing and rule fallback, attachment rejection and
serving, Telegram linking, bot endpoints, and export/import/backup.
