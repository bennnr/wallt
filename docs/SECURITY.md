# wallt security

## Threat model

Single-owner, internet-exposed finance app. Primary risks: credential theft,
leaked Telegram/LLM/tunnel tokens, malicious uploads, SQL injection, and
vulnerable base images. Availability matters, but correctness and privacy of the
ledger come first.

## Controls

- **Auth**: bcrypt (cost 12), JWT HS256, 7-day session, `HttpOnly`,
  `SameSite=Lax`, `Secure` on HTTPS, rotation by changing `JWT_SECRET`.
  Bootstrap admin only created once. Login rate limited per IP/email.
- **Single shared ledger**: the bootstrap owner can create admin users for input. Admins share the ledger and cannot manage users; user management is owner-only. There is intentionally no per-row tenant isolation (this is a household/team workspace).
- **Bot**: separate service token (`BOT_API_TOKEN`, constant-time compare) plus
  a linked Telegram chat; the bot never opens the database. Link codes are
  short-lived and single-use.
- **Voice/audio**: ≤10 MB and ≤3 minutes, downloaded to tmpfs, decoded with
  ffmpeg, transcribed locally with whisper.cpp (`id`), then sent as text to the
  normal draft pipeline. No audio leaves the host.
- **Uploads**: 10 MB cap, magic-byte MIME allow-list (JPEG/PNG/WebP/HEIC/PDF),
  random filenames, no path traversal, `X-Content-Type-Options: nosniff`,
  served only to authenticated users.
- **LLM**: prompts treat OCR/user text as untrusted data; output is validated and
  never auto-approved. No secrets are sent to the model.
- **SQL**: parameterized statements only; integer money; bounded pagination.
- **Containers**: non-root where possible, `no-new-privileges`, `cap_drop: ALL`
  for API/bot/cloudflared, read-only root filesystems with tmpfs, no published
  API/bot ports.
- **Network**: only `web` is published on `127.0.0.1`; Cloudflare tunnel is
  outbound-only. Same-origin cookies via nginx proxy.
- **Secrets**: `.env` is gitignored; `.env.example` has placeholders. `list` is
  gitignored. Never log tokens, passwords, or full request bodies.

## Image and dependency scanning

Run:

```powershell
.\scripts\scan.ps1
# strict CI mode:
.\scripts\scan.ps1 -FailOnFindings
```

Reports are written to `docs/reports/`. Scanned targets: `wallt-api`,
`wallt-web`, `wallt-bot`, `cloudflared`, `alpine`, plus a filesystem scan for Go
modules, npm packages, secrets and Docker misconfigurations.

### Results

Scanned with Trivy (vulnerability DB updated 2026-11-06). Do not delete
findings; record the package, version, fixed version, and either the upgrade or
the accepted risk.

| Image | Critical | High | Action |
| --- | --- | --- | --- |
| `wallt-api:local` (Go 1.26, Alpine 3.22) | 0 | 0 | Clean after upgrading Go 1.23→1.26 and jwt/crypto/sqlite. |
| `wallt-web:local` (nginx-unprivileged 1.31, Alpine 3.24) | 0 | 0 | Clean after `apk upgrade`; runs as UID 101. |
| `wallt-bot:local` (Go 1.26, Alpine 3.22, Tesseract, ffmpeg, whisper.cpp) | 0 | 0 | Clean; voice notes are transcribed locally, no audio sent to the LLM. |
| `wallt-cloudflared:local` (pinned cloudflared 2026.10.7, Alpine 3.22) | 0 | 1 | Upstream `golang.org/x/net` CVE-2026-78661 (fixed in x/net 0.62.0; no newer cloudflared release yet). Risk accepted until the next cloudflared release; revisit 2027-01-31. |
| `alpine:3.22` | 0 | 0 | Clean. |

Remote deployment scan on 2026-11-08: API/web/bot 0 HIGH/CRITICAL; cloudflared has the upstream HIGH above.

Filesystem scan (Go modules, npm lockfile, Dockerfiles, secrets) after fixes:
0 HIGH/CRITICAL vulnerabilities, 0 misconfigurations, 0 secrets. `list` and
`.env` are excluded from the scan so real credentials are never uploaded to the
scanner. Raw reports: `docs/reports/trivy-*.json`, `docs/reports/scan-console.txt`.

## Secret rotation

| Secret | How |
| --- | --- |
| `BOT_TOKEN` | BotFather → Revoke current token → update `.env` → `docker compose up -d bot` |
| `BOT_API_TOKEN` | generate new `wtbot_…` → update `.env` → restart `bot` and `api` |
| `LLM_API_KEY` | rotate at the provider → update `.env` → restart `api` |
| `CLOUDFLARE_TUNNEL_TOKEN` | Zero Trust → Tunnels → rotate token → update `.env` → restart `cloudflared` |
| `JWT_SECRET` | generate 64 hex chars → update `.env` → restart `api` (logs everyone out) |
| Admin password | Settings → change password (or reset DB bootstrap on a fresh volume) |

If a secret is ever committed, treat it as compromised: rotate first, then
remove it from history. `list` must never be copied into the repo.

## Accepted-risk policy

A HIGH/CRITICAL finding may be accepted only when: the affected package is not
reachable from wallt's runtime path, no fixed version exists yet, and the
finding is recorded here with an expiry date. Re-scan after every base-image
bump. Prefer slim/distroless runtime images and pin versions.
