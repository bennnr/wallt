# Mobile UX audit

Audited 2026-11-29 against the live app with Chrome mobile emulation:

| Device | Viewport |
| --- | --- |
| iPhone 13 | 390 × 844 |
| iPhone 17 | 402 × 874 |
| Samsung | 360 × 780 |

## Findings

- No page-level horizontal overflow (`document.scrollWidth === viewport`), but
  the review heatmap is intentionally horizontally scrollable inside its card.
- Many form controls were 12–14 px. On iOS Safari that triggers automatic page
  zoom when an input is focused, making the app feel broken.
- The top navigation scrolled away; users had to return to the top to open the
  menu or change month.
- No safe-area top padding, so the header could sit under a notch/status area.
- Long, uninterrupted scroll: transactions were about 9.4k px tall, dashboard
  about 3k px, and there was no quick way to jump between dashboard sections.
- Bottom navigation is fixed but needed stronger app-like spacing/touch targets.

## Changes

- Sticky glass topbar with safe-area top offset.
- Safe-area-aware top/bottom padding for the app shell and bottom nav.
- All mobile inputs/selects/textarea now use **16 px** font and **44 px**
  minimum height to prevent iOS focus zoom and improve touch targets.
- Dashboard summary cards and Resume KPI cards become a horizontal snap
  carousel on phones instead of a tall 2-column grid.
- Dashboard gets a compact section switcher: Ringkasan, Grafik, Akun, Tagihan,
  Terbaru.
- Transactions day groups now collapse to the first 3 rows per day with
  “Tampilkan N transaksi lain” and “Tampilkan lebih sedikit”; days with more
  than three rows have an expand/collapse control.
- Floating scroll-to-top button appears after scrolling; smooth scroll respects
  `prefers-reduced-motion`.
- Bottom nav, buttons and cards use tap-highlight suppression and
  `touch-action: manipulation`.
- PWA metadata: standalone display, apple-mobile-web-app meta, shortcuts for
  “Catat transaksi” and “Resume bulanan”, Hutan theme color.

## Result

- Inputs with font < 16 px on mobile: **0**.
- Compact selects: **33 px → 44 px**.
- Transaction page height: **≈9,434 px → ≈7,015 px** (28 days, 79 visible rows,
  23 “show more” controls), with progressive expansion.
- Topbar remains visible at `top ≈ 1–47 px` depending on safe area.
- No horizontal page overflow on all three tested widths.
- Review heatmap and monthly table remain horizontally scrollable inside their
  own glass cards without breaking the page.

## Remaining recommendation

Test once on physical iPhone Safari and Samsung Internet, especially:
- notch/status bar safe area,
- keyboard opening inside the quick-add sheet,
- pull-to-refresh/bounce behavior in standalone PWA mode.
