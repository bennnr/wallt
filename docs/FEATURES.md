# wallt feature map

Requirement → implementation. Useful for acceptance testing.

| Requirement | Where |
| --- | --- |
| Daily input per category, without opening a sheet | `/transactions` Quick Add sheet, dashboard FAB, calendar day drawer |
| Easy add/edit/delete and amounts | numeric keypad, presets, +/−, edit sheet, delete confirm, bulk delete |
| Many bank accounts and non-manual splitting | `/accounts`: accounts, transfers, allocation rules (percent/fixed) with preview/apply |
| Income by receiving account | income form has no category picker; category is auto-resolved to the account name |
| Budget management | add/delete rows, fixed Rp or percent of main income account, copy previous month |
| Monthly resume page | `/resume` under Dashboard: cashflow trend, stacked category allocation, savings-rate area, category heatmap, insights, monthly table |
| Dashboard drill-down | category donut and weekly bars link to pre-filtered transactions |
| Daily cashflow | chart shows expenses only (income is monthly) |
| Monthly recurring categories/bills | seeded categories + `/bills` recurring bills, pay/unpay, due status |
| Calm design with a liquid wave transition, green theme | `web/src/theme.css` tokens and wave; **Hutan** default plus Embun/Malam in Settings |
| Go + Docker Compose deployment | `server/`, `docker-compose.yml`, per-service Dockerfiles |
| Cloudflare Tunnel at `wallt.example.com` | `cloudflared` service; target `http://web:8080` |
| Trivy image scanning | `scripts/scan.ps1`, `.sh`, `docs/SECURITY.md`, reports |
| Separate services, easy to move | `web`, `api`, `bot`, `cloudflared`; only `web` published |
| Admin users | owner can add/reset/delete admin users from Sistem → Pengguna; admins share the same ledger and can input data |
| Login page, name `wallt`, icon | `/login`, custom `web/public/logo.svg` (glass wallet + W wave) |
| SQLite / portable storage | WAL SQLite `/data/wallt.db`, JSON export, SQLite backup endpoint/script |
| Telegram text → transaction | bot → `/api/bot/interpret` → LLM/rule parser → draft → approve |
| Screenshot mutasi → rows → per-row category validation | PaddleOCR-VL OCR → LLM JSON rows → `/drafts` review table + Telegram per-row category keyboard → approve |
| Rollback/edit mistakes | draft rollback deletes the approved batch; per-row edit; transaction edit/delete |
| Voice note / audio / video note | bot downloads media, local whisper.cpp (`id`) transcribes, transcript becomes a draft; `/account` or multiple-account prompt prevents silent default |
| Bill/photo upload auto-entry | `/api/attachments` + draft inbox; Telegram photo/document |
| Informative responsive dashboard | `/` summary, charts, accounts, bills, insights; 360 px layout |
| React smoothness | React 18 + Vite, Recharts, CSS transitions, reduced-motion support |
| Multi-agent build/scan/testing | parallel backend/frontend/bot Task agents, then integration/QA |

## Suggested next features (not in v1)

- Recurring income templates and payday reminders in Telegram.
- Sinking-fund envelopes with monthly auto-top-up.
- CSV/PDF statement import beyond screenshots.
- Shared household mode (multi-user with per-account permissions).
- Receipt line-item parsing (item, qty, price) when the OCR model supports it.
- Budget alerts and "safe to spend per day" notification at 20:00 WIB.
- Read-only public dashboard link or a monthly PDF report.
- Litestream continuous replication to S3/R2 for off-site backup.
