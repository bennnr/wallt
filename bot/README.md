# wallt Telegram bot

Thin long-polling Telegram client for the wallt API. The bot never opens SQLite;
it authenticates to the API with `X-Bot-Token` and `X-Telegram-Id` and stores no
link state locally.

## Commands

| Command | Purpose |
| --- | --- |
| `/start` | Greeting, link status, and onboarding |
| `/help` | Command list |
| `/link CODE` | Link this Telegram chat using a code from web Settings |
| `/today` | Today's summary, top categories, recent rows |
| `/month [YYYY-MM]` | Monthly summary, top categories, recent rows |
| `/drafts` | Pending drafts |
| `/accounts` | Accounts and balances |
| `/account [ID]` | Select the account used by approve |
| `/add <text>` | Interpret text and create a pending draft |
| `/ask <question>` | Answer a question about your wallt data (never creates a draft) |
| `/cat <row> <category>` | Change one row's category on the newest draft |
| `/date <row> <YYYY-MM-DD>` | Change one row's date |
| `/amount <row> <amount>` | Change one row's amount (`25rb`, `25.000`, `25000`) |
| `/approve [draft_id]` | Approve a draft (newest when omitted) |
| `/reject [draft_id]` | Reject a draft (newest when omitted) |
| `/rollback [draft_id]` | Points to the web rollback page |
| `/cancel` | Clear the selected approve account |

Plain text (for example `makan siang 25rb`) and receipt photos/documents are sent
to `/api/bot/interpret`. Every result becomes a reviewable draft with Approve,
Reject, Review web, and Validasi baris buttons. Nothing is auto-approved.

## Natural-language questions

Plain text and transcribed voice notes are first sent to `/api/bot/ask`. When
the API recognises a question it replies directly, no command needed:

- `berapa pengeluaran hari ini?`
- `rata-rata pengeluaran minggu ini berapa?` → `kalau minggu lalu?`
- `kategori paling boros bulan ini apa?`
- `tagihan apa yang belum dibayar?`
- `masih aman gak buat belanja sampai akhir bulan?`
- `bandingkan pengeluaran bulan ini vs bulan lalu`
- `check transaksi hari senin`, `senin lalu`, `pengeluaran hari minggu`
- `check transaksi tanggal 15`, `tgl 1`, `transaksi 15/12`
- `how much did I spend this week?`

Questions about one day (a weekday or `tanggal N`) list that day's
transactions with its totals, unless they ask for a figure (`berapa`, `total`).

When the API answers `not_question` (for example `makan siang 25rb`,
`gajian 10jt`, `bensin 50k kemarin`) or the ask call fails, the text goes to
`/api/bot/interpret` exactly as before, so transaction input never breaks.
`/ask <question>` forces the question path.

The bot keeps a short per-chat history in memory (last 6 turns, cleared after
30 minutes idle or on restart) and sends it with each question so follow-ups
work. Answers are computed by the API from the ledger; with an LLM configured
the API also phrases them, otherwise it uses an Indonesian template. See
`docs/API.md` (Ask) for the contract.

`Validasi baris` sends one message per row with that row's categories, two buttons
per line, paged when needed, plus Skip. Incoming rows use income categories and
outgoing rows use expense categories. Tap a category to PATCH the row and edit the
message in place.

With more than one account, approve uses the account selected by `/account`, then
an account named `Utama`, otherwise it asks for `/account ID`. When only one
account exists it is used directly. Rollback is web-only because the bot contract
exposes reject but not rollback.

## Environment

| Variable | Default | Purpose |
| --- | --- | --- |
| `BOT_TOKEN` | required | Telegram bot token |
| `BOT_API_TOKEN` | required | wallt API service token |
| `API_BASE_URL` | `http://api:8080` | wallt API base URL |
| `PUBLIC_BASE_URL` | `https://wallt.example.com` | Web links and draft deep links |
| `OCR_ENABLED` | `true` | Retry with local Tesseract after `image_unreadable` |
| `TZ` | `Asia/Jakarta` | Date/month parsing and display |

Secrets are never logged. Startup logs only the API URL, public URL, OCR flag,
timezone, and that credentials are configured.

## Local verification

Go is not required on the host; use Docker:

```powershell
docker run --rm -v "X:\project\wallet\bot:/src" -w /src -e GOFLAGS=-mod=mod golang:1.23 sh -c "go mod tidy && go vet ./... && go test ./..."
docker build -t wallt-bot:dev X:\project\wallet\bot
```

The image is multi-stage: a static Go binary (`CGO_ENABLED=0`) on `alpine:3.20`
with CA certificates, timezone data, and Tesseract `ind+eng`. It runs as the
non-root `wallt` user, exposes no ports, and uses a long-polling outbound
connection only.

## Notes

- API failures with `403 code=not_linked` are answered with link instructions.
- Messages are HTML-escaped and split below Telegram's 4096-character limit.
- Callback payloads fit in 64 bytes. Extremely large IDs fall back to a base36
  payload prefixed with `x`; normal IDs stay decimal.
- `/cat`, `/date`, and `/amount` target the newest pending draft. Use `/drafts`
  and `/approve ID` to work on older drafts.
- The Telegram update offset is kept in memory. A restart can replay recent
  updates, which only creates drafts for review; it never auto-approves.
- Temporary OCR/image files are created under `/tmp` and removed after handling.
