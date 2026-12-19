# History import (monthly workbook)

wallt can import past months from a spreadsheet so the dashboard starts with
history. The tools in `tools/` were written for a workbook with one sheet per
month: 7-day expense blocks with a category grid, income and bill tables with a
"paid" checkbox, and a free-text note row per day. Adapt the row/column
constants and label maps at the top of `tools/extract_history.py` to your own
layout.

## Rules applied

- One main account (e.g. **Utama**) receives all history; no per-month archive
  account is created.
- Daily expense aggregates become one transaction per category per day.
- Income is one monthly transaction per income category on day 1.
- Labels listed in `BILL_CANONICAL` are recorded as bill transactions and
  marked paid through `bill_payments` for that month.
- Other bill labels (`CONVERTED_BILL_CATEGORY`, e.g. `PDAM`, `SERVICE AC`) are
  recorded as daily expenses on day 1 using existing categories. No new
  categories are created.
- No recurring bill definitions or budgets are created.
- Import is idempotent via `source=history` + `external_id`.
- Month totals are validated against the workbook's summary sheet before a file
  is written, and again before the database transaction commits.

## Extract a month locally

Requires Python 3 with `openpyxl`:

```bash
python3 tools/extract_history.py \
  --xlsx path/to/workbook.xlsx \
  --month April --year 2026 \
  --output history/2026-04.json
```

The output is a portable JSON file with the account, categories,
transactions, day notes and the expected totals used for validation. Keep these
files out of git: they contain your real data.

## Apply on the server

Stop the writers, back up, dry-run, then apply:

```bash
docker compose stop api bot
docker run --rm \
  -v wallt_wallt-data:/data \
  -v "$PWD/tools:/tools:ro" \
  -v "$PWD/history:/history:ro" \
  python:3.12-alpine \
  python /tools/apply_history.py --db /data/wallt.db --input /history/2026-04.json
# re-run with --apply once the dry-run output looks right
docker compose start api bot
```

Always back up `/data/wallt.db` first (see `docs/DEPLOY.md`).
