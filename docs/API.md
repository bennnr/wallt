# wallt API contract (v1)

Base: `/api`. Same-origin web requests use the `wallt_session` HttpOnly cookie.
The bot uses `X-Bot-Token` and `X-Telegram-Id`. All money values are **integer
rupiah**. Dates are `YYYY-MM-DD`; months are `YYYY-MM`; timestamps are RFC3339.

Errors:

```json
{"error":{"code":"validation_error","message":"amount must be > 0","field":"amount"}}
```

`400` validation, `401` unauthenticated, `403` forbidden, `404` missing,
`409` conflict, `422` unprocessable, `429` rate limited, `500` server error.

## Auth

| Method | Path | Body | Response |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | `{email,password}` | `{user}` + Set-Cookie |
| POST | `/api/auth/logout` | – | `{ok:true}` |
| GET | `/api/auth/me` | – | `{user}` |
| POST | `/api/auth/password` | `{current_password,new_password}` | `{ok:true}` |

`user = {id,email,name,role,created_at}`.

## Users (owner only)

The owner can create additional **admin** users for data entry. Admins share the
same ledger; they cannot access user management.

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/users` | → `[User]` |
| POST | `/api/users` | `{name,email,password}` → `{user}` (role `admin`) |
| PATCH | `/api/users/{id}` | `{name?,email?,password?}` → `{user}` |
| DELETE | `/api/users/{id}` | → `{ok,deleted}`; only role `admin`, never the owner |

Password minimum 8 characters. Duplicate email returns `409 email_taken`.
Admin deletion invalidates future logins; existing ledger data is retained.

## Accounts

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/accounts?month=YYYY-MM` | – → `[Account]`; with `month`, includes `month_income`, `month_expense`, `month_net` |
| POST | `/api/accounts` | `{name,type,institution?,color?,initial_balance?,goal_amount?,sort_order?}` |
| PATCH | `/api/accounts/{id}` | any of the above |
| DELETE | `/api/accounts/{id}` | – (409 if transactions exist; archive instead) |
| POST | `/api/accounts/{id}/transfer` | `{to_account_id,amount,date,note?}` → `{transaction}` |

`type` ∈ `bank|ewallet|cash|savings|credit`.

```json
{"id":1,"name":"Utama","type":"bank","institution":"Bank Demo","color":"#7dd3fc",
 "initial_balance":0,"balance":1234500,"month_income":9500000,
 "month_expense":3215000,"month_net":6285000,
 "goal_amount":0,"archived":false,"sort_order":1}
```

## Categories

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/categories?kind=expense\|income\|saving` | → `[Category]` |
| POST | `/api/categories` | `{name,kind,group,description?,icon?,color?}` |
| PATCH | `/api/categories/{id}` | any field incl. `archived` |
| DELETE | `/api/categories/{id}` | – (archive if used) |

```json
{"id":3,"name":"Food","kind":"expense","group":"Living","description":"...",
 "icon":"utensils","color":"#fca5a5","archived":false}
```

## Transactions

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/api/transactions` | query: `from,to,type,category_id,account_id,q,limit=50,offset=0` |
| POST | `/api/transactions` | body below |
| GET | `/api/transactions/{id}` | → `{transaction}` |
| PATCH | `/api/transactions/{id}` | any mutable field |
| DELETE | `/api/transactions/{id}` | hard delete, including a single row from an approved draft batch (its draft-row link is cleared) |
| DELETE | `/api/transactions?ids=1,2,3` | bulk delete |

Create body:

```json
{"type":"expense","date":"2026-11-02","amount":25000,
 "account_id":1,"to_account_id":null,"category_id":4,
 "note":"makan siang","merchant":"warteg","attachment_id":null}
```

`type` ∈ `expense|income|transfer|saving|bill`. For `transfer`, `to_account_id`
is required and `category_id` is ignored. `saving` moves money from `account_id`
to `to_account_id` (default savings account) and is excluded from expense. For
`income`, `category_id` is optional and ignored: the API resolves/creates an
income category named after the receiving account.

List response: `{items:[Transaction],total,limit,offset}`.

`Transaction` embeds `account`, `to_account`, `category` objects and
`attachment: {id,url,mime,original_name}|null`.

## Day notes

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/day-notes?from=&to=` | → `[{date,note}]` |
| PUT | `/api/day-notes/{date}` | `{note}` → `{date,note}` |

## Dashboard

`GET /api/dashboard?month=YYYY-MM&account_id=` →

```json
{
  "month":"2026-11",
  "summary":{"income":0,"expense":0,"bills":0,"saving":0,"net":0,
    "budget_total":0,"spent_total":0,"remaining":0,"safe_to_spend":0},
  "categories":[{"category_id":1,"name":"Food","group":"Living","color":"#fca5a5",
    "budget":0,"spent":0,"remaining":0,"pct":0}],
  "daily":[{"date":"2026-11-01","expense":0,"income":0}],
  "weekly":[{"week":1,"label":"1-7","start_date":"2026-11-01","end_date":"2026-11-07","expense":0}],
  "accounts":[Account],
  "bills":[{"id":1,"name":"PLN","amount":500000,"due_day":1,
    "status":"paid|due|overdue|unpaid","paid_at":null,"transaction_id":null}],
  "recent":[Transaction],
  "insights":["Food sudah 82% dari budget"]
}
```

`status` compares the current month's `bill_payments` and `due_day`.

## Review (high-level monthly)

`GET /api/review?year=YYYY` →

```json
{
  "year":"2026",
  "months":[{"month":"2026-03","label":"March 2026","income":0,"expense":0,
    "bills":0,"saving":0,"net":0,"outflow":0,"savings_rate":0,
    "budget_total":0,"spent_total":0,"transaction_count":0,
    "bills_paid":0,"bills_outstanding":0,
    "groups":{"Living":0,"Lifestyle":0,"Family":0,"Bills":0,"Other":0},
    "top_category":"Food","top_amount":0,"categories":[]}],
  "totals":{"income":0,"outflow":0,"net":0,"average_net":0,
    "average_outflow":0,"savings_rate":0,"months":0,
    "surplus_months":0,"deficit_months":0,
    "best_month":"2026-04","best_net":0,"worst_month":"2026-11","worst_net":0},
  "categories":[{"category_id":1,"name":"Food","group":"Living",
    "color":"#...","total":0,"months":{"2026-03":0}}],
  "insights":["..."]
}
```

The endpoint reuses the monthly dashboard projection. It includes months that
only have budgets and returns at most 24 months. All values are integer rupiah
except rates, which are percentages.

## Budgets

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/budgets?month=YYYY-MM` | → `[Budget]` |
| GET | `/api/budgets/base?month=YYYY-MM` | `{month,account_id,account_name,income,total_income}` |
| PUT | `/api/budgets/base` | `{account_id}` (main income account for percentage budgets) |
| PUT | `/api/budgets` | `{month,category_id,amount,percent_bp}` (upsert one) |
| PUT | `/api/budgets/bulk` | `{month,items:[{category_id,amount,percent_bp}]}` |
| DELETE | `/api/budgets/{id}` | remove a budget row |

`Budget = {id,month,category_id,amount,percent_bp,spent}`. `percent_bp` uses
basis points (1000 = 10% of the selected main income account). When
`percent_bp > 0`, `amount` is calculated on GET; when `percent_bp = 0`, `amount`
is the fixed rupiah budget. `spent` is included on GET.

## Bills

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/bills` | → `[Bill]` (`?month=YYYY-MM` includes status) |
| POST | `/api/bills` | `{name,amount,category_id,account_id,due_day,recurrence,active,notes?}` |
| PATCH | `/api/bills/{id}` | any field |
| DELETE | `/api/bills/{id}` | – |
| POST | `/api/bills/{id}/pay` | `{month:"YYYY-MM",date?,account_id?,amount?}` → `{transaction,bill}` |
| POST | `/api/bills/{id}/unpay` | `{month}` → `{ok:true}` (rollback the transaction) |

`recurrence` ∈ `monthly|weekly|yearly|once`. `POST /pay` is idempotent per month.

## Allocation rules

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/allocations` | → `[AllocationRule]` |
| POST | `/api/allocations` | `{name,kind,value,target_account_id,priority?,active?}` |
| PATCH | `/api/allocations/{id}` | any field |
| DELETE | `/api/allocations/{id}` | – |
| POST | `/api/allocations/preview` | `{amount,account_id}` → `{amount,lines:[{rule_id,name,kind,value,target_account_id,target_account_name,amount}],unallocated}` |
| POST | `/api/allocations/apply` | `{amount,account_id,date,rule_ids?}` → `{transactions:[Transaction]}` |

`kind` ∈ `percent|fixed`. Percent values are basis points (1000 = 10%) to keep
integers exact; fixed values are rupiah. Rounding remainder goes to `unallocated`.

## Drafts (OCR / LLM review)

| Method | Path | Body |
| --- | --- | --- |
| GET | `/api/drafts?status=pending` | → `[Draft]` |
| POST | `/api/drafts` | JSON `{text?,attachment_id?,source?}` or multipart `file` + optional `caption` |
| GET | `/api/drafts/{id}` | → `{draft}` |
| PATCH | `/api/drafts/{id}` | `{rows:[{id,date?,amount?,direction?,category_id?,account_id?,description?,selected?}]}` |
| POST | `/api/drafts/{id}/approve` | `{row_ids?:[], account_id?}` → `{draft,transactions}` |
| POST | `/api/drafts/{id}/reject` | – → `{draft}` |
| POST | `/api/drafts/{id}/rollback` | – → `{draft}` (deletes the approved batch) |

`Draft = {id,source,status,raw_text,confidence,attachment_id,attachment,
created_at,approved_at,batch_id,rows:[DraftRow]}`.
`DraftRow = {id,draft_id,date,description,amount,direction,category_id,category,
account_id,confidence,selected,transaction_id,sort_order}`.
`direction` ∈ `out|in`; `status` ∈ `pending|approved|rejected|rolled_back`.

Approve requires every selected row to have `amount > 0`, a date, a category,
and an account. Pass `account_id` in the approve body (or set it per row) — the
server no longer silently falls back to the first account. Rows with `direction=in` become income, `out` become expense. The whole
approval is one DB transaction and gets a `batch_id`. Deleting an approved row
individually is allowed; the linkage is cleared, and a later rollback removes the
remaining rows in that batch. Rollback never touches manually edited rows.

## Attachments

| Method | Path | Body |
| --- | --- | --- |
| POST | `/api/attachments` | multipart `file` (image/jpeg,png,webp,heic or pdf; ≤10 MB) → `{id,url,mime,original_name}` |
| GET | `/uploads/{name}` | auth cookie; streams file |
| DELETE | `/api/attachments/{id}` | – |

## Telegram linking

| Method | Path | Auth |
| --- | --- | --- |
| POST | `/api/telegram/link-code` | web → `{code,expires_at,deep_link}` |
| GET | `/api/telegram/links` | web → `[{id,telegram_user_id,username,created_at}]` |
| DELETE | `/api/telegram/links/{id}` | web |

The bot calls `POST /api/bot/link` with `{code,telegram_user_id,chat_id,username}`.

## Bot API (service auth)

Headers: `X-Bot-Token: <BOT_API_TOKEN>`, `X-Telegram-Id: <id>`, optional
`X-Telegram-Chat-Id`. The API resolves the linked owner; unlinked returns `403`
with `code:"not_linked"`.

| Method | Path | Body / result |
| --- | --- | --- |
| POST | `/api/bot/link` | `{code,telegram_user_id,chat_id,username}` → `{linked:true,user}` |
| GET | `/api/bot/link-status?telegram_user_id=` | → `{linked,user?}` |
| POST | `/api/bot/interpret` | `{telegram_user_id,chat_id,text?,image_base64?,mime?,ocr_text?,caption?}` → `{draft,reply}` |
| POST | `/api/bot/ask` | `{text,history?,force?}` → `{kind:"answer",answer,used_llm}` or `{kind:"not_question"}` (see [Ask](#ask-natural-language-questions)) |
| GET | `/api/bot/drafts?status=pending` | → `[Draft]` |
| POST | `/api/bot/drafts/{id}/approve` | `{row_ids?:[],account_id?}` → `{draft,transactions}` |
| POST | `/api/bot/drafts/{id}/reject` | → `{draft}` |
| PATCH | `/api/bot/drafts/{id}/rows/{rowId}` | `{category_id?,date?,amount?,direction?,selected?}` → `{row}` |
| GET | `/api/bot/today` | → `{date,summary,transactions,day_note}` |
| GET | `/api/bot/summary?month=YYYY-MM` | dashboard summary subset |
| GET | `/api/bot/accounts` | → `[Account]` |
| GET | `/api/bot/categories?kind=` | → `[Category]` |

`interpret` pipeline:

1. If `image_base64` is present, send it to `LLM_VISION_MODEL` (OpenAI-compatible
   `image_url` data URI) to obtain OCR text. If that fails, use `ocr_text` sent by
   the bot (local Tesseract), otherwise return `422 code:"image_unreadable"`.
2. Send text (or OCR text) to `LLM_MODEL` with a strict JSON schema prompt:
   `{transactions:[{date,description,amount,direction,category,confidence}]}`.
3. Validate/normalise; resolve categories by name (case-insensitive) and fall
   back to `Etc`; create a pending draft with rows.
4. If the LLM is unavailable, use the deterministic Indonesian parser
   (`makan gorengan 20K` → Food 20000, `gaji 12jt` → Gaji 12000000, relative
   dates). Never auto-approve.

## Ask (natural-language questions)

| Method | Path | Auth |
| --- | --- | --- |
| POST | `/api/ask` | web session cookie |
| POST | `/api/bot/ask` | bot headers (`X-Bot-Token` + linked `X-Telegram-Id`) |

Both endpoints share one implementation and answer questions about the ledger
in plain Indonesian or English, without a command prefix.

Request:

```json
{"text":"rata-rata pengeluaran minggu ini berapa?",
 "history":[{"role":"user","text":"berapa pengeluaran hari ini?"},
            {"role":"assistant","text":"Pengeluaran hari ini Rp125.000 dari 3 transaksi."}],
 "force":false}
```

- `text` is required. Texts longer than 1000 characters are treated as
  transaction input (`not_question`); questions are cut to 500 characters.
- `history` is optional. Only `user`/`assistant` turns are kept, at most the
  last 6, each cut to 400 characters. It lets follow-ups such as
  `kalau minggu lalu?` reuse the previous question.
- `force: true` skips intent detection and always answers (used by the bot's
  `/ask` command).

Responses (`200`):

```json
{"kind":"answer","answer":"Rata-rata pengeluaran per hari minggu ini (14–20 Des 2026): Rp50.000.\nTotal Rp200.000 selama 4 hari (6 transaksi).","used_llm":false}
```

```json
{"kind":"not_question"}
```

`not_question` means the text looks like transaction input; callers should send
it to `/api/bot/interpret` (or `POST /api/drafts`) exactly as before.
`used_llm` is `true` only when the final wording came from the LLM. Answers
made of rows (`list`, `max`, `min`, `breakdown`) always use the template, so
every row keeps its date, amount and note. When a question names a weekday or a day of the month, the dates in the
LLM's plan are replaced by the rule parser's.
Errors: `400` empty text, `401` bad bot token or session, `403 not_linked`.

Pipeline:

1. **Intent.** A rule-based Indonesian/English classifier returns question,
   transaction, or unknown. Question signals (`?`, `berapa`, `rata-rata`,
   `how much`, `bandingkan`/`vs`, `ringkasan`/`laporan`, `paling`/`terbesar`,
   `saldo`, `budget`, `tagihan … belum`, …) win over amounts, so
   `berapa transaksi di atas 100rb?` is a question while `makan siang 25rb`,
   `gajian 10jt` and `bensin 50k kemarin` are transactions. Only `unknown`
   texts are sent to the LLM for classification; without an LLM they are
   `not_question`.
2. **Plan.** With an LLM, the question (plus history, today's date in `TZ`,
   week = Monday–Sunday, and the real category/account names) becomes a strict
   JSON plan:
   `{metric,type,from,to,compare_from,compare_to,category,account,group_by,limit,q,min_amount,max_amount}`.
   `metric` ∈ `sum|count|average_per_day|average_per_transaction|max|min|list|breakdown|compare|balance|bills|budgets|safe_to_spend`;
   `type` ∈ `expense|income|saving|bill|all`;
   `group_by` ∈ `none|category|day|week|month|account`. The plan is validated
   and clamped (ranges ≤ ~3 years, `limit` ≤ 20, names matched
   case-insensitively; an unknown category becomes a note/merchant search). A
   rule-based planner handles common phrases (`hari ini`, `kemarin`,
   `minggu/pekan ini/lalu`, `seminggu`/`sepekan`, `bulan ini/lalu`, `sebulan`,
   `tahun ini`, `setahun`, `N hari terakhir`, month names, `per kategori`,
   `terbesar`, `masih aman`/`sisa`/`safe to spend`, …) when the LLM is off or
   its plan is invalid. Spending words (`jajan`, `belanja`, `boros`, `habis`,
   `keluarin`, `spent`) and filler words (`ya`, `sih`, `aja`, `gak`, `buat`,
   `sampai`, `aku`, `tadi`, …) never become a keyword search. The LLM never
   writes SQL. The LLM gets the weekday and date of every day of this week
   and last week (`calendar.this_week_days`, `calendar.last_week_days`).

   Single days:
   - Weekdays (`senin`, `selasa`, `rabu`, `kamis`, `jumat`/`jum'at`, `sabtu`,
     `minggu`/`ahad`, `monday`…`sunday`). `hari senin` or `senin` is the most
     recent Monday on or before today (today if it is Monday). `senin lalu`,
     `senin kemarin` and `last monday` are the most recent Monday before
     today. `senin minggu lalu` and `monday last week` are Monday of last
     week. `senin ini` and `this monday` are Monday of this week.
   - `minggu` is a week in `minggu ini/lalu/kemarin`, `N minggu terakhir`,
     `per minggu`, `minggu depan`, `minggu terakhir`, `minggu mana` and
     similar. It is Sunday in `hari minggu` or when it stands alone.
   - Day of month: `tanggal 15`, `tgl 15`, `tgl. 15` and `tanggal 3 kemarin`
     mean day N of this month if N ≤ today's day, otherwise day N of last
     month. `15 des`, `tanggal 15 november`, `15/12`, `15-12` and
     `15/12/2025` use that month, in the current year, or last year if the
     date is still in the future. `tanggal 15 bulan lalu` is day 15 of last
     month. `tanggal 1 sampai 15` and `tgl 25-5` are ranges. A day past the
     end of the month is clamped to its last day (`tanggal 31` in a 30-day
     month is the 30th). Day numbers above 31 are ignored.
   - Two single days in one question (`dari senin sampai rabu`) become the
     range between them.

   `list` is chosen for `cek`/`check`/`lihat`/`tampilkan`/`show`/`list`/
   `apa aja` (+ `transaksi`/`pengeluaran`/`pemasukan`) and for a bare
   `transaksi …`. A single-day question that asks for no other metric
   (no `berapa`, `total`, `jumlah`, `rata-rata`, `terbesar`, …) is also a
   `list`. Lists default to `type: all`, so income rows are included unless a
   type is named. A single-day list shows up to 10 rows by default.
3. **Compute.** Parameterised SQLite reads produce the facts. `expense` means
   all spending (type `expense` plus `bill`) and is always reported with its
   split; transfers and savings are never spending. `safe_to_spend` reuses the
   dashboard summary for that month: `safe_to_spend` ("Aman dibelanjakan"),
   `net` ("Sisa bulan ini"), unpaid bills and the allocation savings target,
   plus the days left and a per-day amount for the current month. A baseline
   (today, this week, this month totals) is always attached.
4. **Phrase.** With an LLM, the question, facts and history are turned into a
   short answer that may use only the provided numbers (`Rp1.234.567`). Notes
   and names are passed as untrusted data. Otherwise, or when the LLM fails or
   times out (each LLM step is capped at `min(LLM_TIMEOUT, 20s)`), a
   deterministic Indonesian template answer is returned.

   List facts carry `result.count` and, for `type: all`, `totals` (income,
   spending, saving for the whole period), so the header covers every row
   even when only `limit` rows are shown. Template examples:

   ```text
   Transaksi Senin, 14 Des 2026: 3 transaksi. Keluar Rp259.000, masuk Rp0.
   1. Transport · Rp34.000 · Ojol ke kantor
   2. Entertain · Rp74.000 · Main futsal
   3. Entertain · Rp151.000
   ```

   ```text
   Transaksi minggu lalu (7–13 Des 2026): 17 transaksi. Keluar Rp1.400.000, masuk Rp0.
   5 terbaru:
   1. 13 Des · Food · Rp84.000
   …
   ```

   Income, saving and transfer rows in an all-types single-day list are
   marked, for example `Gaji (pemasukan) · Rp10.000.000`. When a day has more
   rows than shown, the answer ends with `Masih ada N transaksi lainnya.` An
   empty day reads `Tidak ada transaksi pada Senin, 14 Des 2026.` For
   today and yesterday the label is `hari ini (Sabtu, 19 Des 2026)` or
   `kemarin (Jumat, 18 Des 2026)`.

## Export / import / backup

| Method | Path | Result |
| --- | --- | --- |
| GET | `/api/export` | full JSON: accounts, categories, transactions, day_notes, budgets, bills, allocation_rules, drafts |
| GET | `/api/backup` | `application/vnd.sqlite3` consistent snapshot (`VACUUM INTO`) |
| POST | `/api/import` | `{data}` merge (IDs regenerated, dedupe by `external_id`) |
| GET | `/api/stats` | `{transactions,accounts,categories,db_bytes,last_backup_at}` |

## Health

`GET /healthz` → `{status:"ok"}`. `GET /readyz` checks DB and upload dir.
These are unauthenticated and are used by Docker healthchecks and the smoke test.

## Config (env)

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | API listen port |
| `DB_PATH` | `/data/wallt.db` | SQLite file |
| `UPLOAD_DIR` | `/data/uploads` | attachments |
| `JWT_SECRET` | required | ≥32 bytes |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `ADMIN_NAME` | required | bootstrap owner |
| `COOKIE_SECURE` | `auto` | `auto|true|false` |
| `PUBLIC_BASE_URL` | `https://wallt.example.com` | links/deep links |
| `BOT_USERNAME` | `wallt_bot` | `t.me/<username>?start=CODE` deep link (also accepts `TELEGRAM_BOT_USERNAME`) |
| `WEB_HOST_PORT` | `8088` | Compose host port mapped to `web:8080` |
| `BOT_API_TOKEN` | required | bot service auth |
| `BOT_TOKEN` | required (bot) | Telegram token |
| `LLM_BASE_URL` | – | OpenAI-compatible base, e.g. `https://.../v1` |
| `LLM_API_KEY` | – | LLM key |
| `LLM_MODEL` | `google/gemma-4-26B-A4B-it` | text model |
| `LLM_VISION_MODEL` | `PaddleOCR-VL` | OCR model |
| `LLM_TIMEOUT` | `60s` | per request |
| `SEED_ON_EMPTY` | `true` | import `seed/ledger.json` when empty |
| `OCR_ENABLED` | `true` (bot) | local Tesseract fallback for screenshots |
| `STT_ENABLED` | `true` (bot) | transcribe voice notes/audio/video notes |
| `WHISPER_BIN` | `whisper-cli` | local whisper.cpp binary |
| `WHISPER_MODEL` | `/opt/whisper/ggml-base-q5_1.bin` | bundled Indonesian-capable model |
| `FFMPEG_BIN` | `ffmpeg` | decode Telegram OGG/MP4 audio to 16 kHz WAV |
| `TZ` | `Asia/Jakarta` | dates/bills |
