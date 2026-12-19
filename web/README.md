# wallt web

React 18 + Vite single-page app for **wallt**, a self-hosted personal finance
app. The UI is plain JSX with hand-written CSS (no component library), Recharts
for graphs, and lucide-react for icons.

## Stack

- React 18, React Router 7, Vite 5
- Recharts 2, lucide-react, date-fns
- Vitest for unit tests
- nginx 1.27 serves the production bundle and proxies `/api/` and `/uploads/`

## Commands

Node is not required on the host; use Docker:

```powershell
docker run --rm -v "${PWD}/web:/src" -w /src node:22-alpine sh -c "npm install"
docker run --rm -v "${PWD}/web:/src" -w /src node:22-alpine sh -c "npm run build"
docker run --rm -v "${PWD}/web:/src" -w /src node:22-alpine sh -c "npm test -- --run"
```

`npm ci` works from the committed `package-lock.json`.

Local development can run `npm run dev`; Vite proxies `/api` and `/uploads` to
`http://localhost:8080`.

## Routes

| Route | Purpose |
| --- | --- |
| `/login` | Session login, error states, no demo account |
| `/` | Dashboard: summary, category donut, daily and weekly charts, accounts, bills, insights, recent transactions |
| `/transactions` | Search/filter, grouped list, edit/delete, bulk delete, CSV export, quick-add keypad |
| `/calendar` | Month grid with daily totals and note markers, day drawer with note editor and quick add |
| `/accounts` | Account CRUD/archive, transfer, allocation rules with preview/apply |
| `/budgets` | Monthly per-category budget inputs, progress, totals, copy previous month |
| `/bills` | Due status, add/edit, pay/unpay, active toggle, next due |
| `/drafts` | OCR/LLM/Telegram draft review, row editing, approve/reject, batch rollback, attachment preview |
| `/settings` | Telegram link code and chats, categories, JSON export, SQLite backup, stats, theme, password, logout |

## API integration

`docs/API.md` is the source of truth. The client:

- sends `credentials: 'include'` on every request;
- redirects to `/login` on `401` through an auth context event;
- bootstraps with `GET /api/auth/me`;
- uses integer rupiah everywhere and formats with `Rp1.234.567`;
- reads `{items,total,limit,offset}` from transactions and arrays elsewhere;
- uploads drafts via multipart `file` and reads attachment URLs from the API.

Assumptions documented for integration:

- `GET /api/drafts?status=...` accepts `approved`, `rejected`, and `rolled_back`
  in addition to the documented `pending` filter.
- Draft list objects include `rows`; when a list item omits them the client
  fetches `GET /api/drafts/{id}`.
- `attachment.url` is a same-origin `/uploads/...` path (or absolute URL);
  images render directly with the session cookie.
- Bill objects returned with `?month=` include `status`, `paid_at`, and optional
  category/account objects. The dashboard bill list can be sparse; paying uses
  only `id`, `name`, `amount`, and `due_day`.
- Allocation percent values are basis points (`1000 = 10%`); fixed values are
  rupiah. Rounding remainder is displayed from the API's `unallocated`.
- Calendar day cells use compact labels for space; full rupiah amounts are in
  the day drawer, titles, and every list/detail view.
- CSV export is generated client-side from the current filters (no server
  export endpoint needed).

## Environment

| Variable | Default | Purpose |
| --- | --- | --- |
| `VITE_PUBLIC_BASE_URL` | `https://wallt.example.com` | Fallback deep-link base when the API does not return `deep_link` |

Create `.env.local` with `VITE_PUBLIC_BASE_URL=...` if the public URL changes.
Never commit `.env` files.

## Design notes

- Tokens, the app shell and the liquid wave live in `src/theme.css`; page
  styles in `src/styles.css` read those tokens. Surfaces are flat and solid;
  liquid is the only flourish.
- Page and theme changes run inside a View Transition: the new screen rises
  behind a wavy waterline (`withWave` in `src/lib/wave.js`). Browsers without
  View Transitions, or with reduced motion requested, switch instantly.
- The dashboard's "Sisa bulan ini" fills with liquid to the share of income
  still left this month.
- Themes: Hutan (`emerald`, default), Embun (`frost`, light) and Malam
  (`obsidian`); the choice is persisted in local storage and applied before
  first paint through `data-theme`.
- Plus Jakarta Sans (bundled through `@fontsource-variable`), tabular numerals
  for money, sentence-case labels.
- `npm run lint` (also run by `npm run build`) fails on undefined identifiers.
- Responsive from 320 px: desktop sidebar, mobile bottom navigation with center
  quick-add action, safe-area insets, and no horizontal overflow.
- Modal focus trapping, Escape to close, visible focus rings, labelled controls,
  `aria-live` toasts, and `prefers-reduced-motion` support.
- No production mock data. Every screen has loading, error, and empty states.

## Docker

`Dockerfile` builds with `node:22-alpine` and copies the output into
`nginx:1.27-alpine`. `nginx.conf` provides SPA fallback, gzip, immutable asset
caching, security headers, `client_max_body_size 12m`, and proxies the API and
uploads. The image exposes port 80 and has a healthcheck on `/`.

## Tests

Vitest covers rupiah formatting, date/month helpers, and the quick-add reducer
(including transfer/saving validation).
