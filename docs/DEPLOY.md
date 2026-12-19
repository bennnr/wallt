# wallt deployment

## What runs

```
Internet -> Cloudflare edge -> cloudflared (container) -> web:8080 -> api:8080 -> /data/wallt.db
                                                        |
                                                        +-- static React SPA
Telegram -> bot (outbound long polling) -> http://api:8080
```

Only `web` has a host mapping (`127.0.0.1:8088:8080`) for local diagnostics.
`api`, `bot` and `cloudflared` are reachable only inside the compose network.

## Ports to use with Cloudflare Tunnel

| Tunnel mode | Public hostname service target | Notes |
| --- | --- | --- |
| cloudflared in this compose file, dashboard target `http://localhost:8088` | `http://web:8080` | The container entrypoint runs `socat` on `127.0.0.1:8088` and forwards it to `web:8080`, so the existing dashboard route works without changing it. |
| cloudflared in this compose file, dashboard target `http://web:8080` (preferred) | `http://web:8080` | Use the compose service DNS name. Do **not** use `localhost` unless the socat bridge is present. |
| cloudflared installed on the host | `http://127.0.0.1:8088` | Host port published by compose. |
| direct API debugging only | `http://api:8080` | Inside the compose network; never expose publicly. |

The container has no inbound port requirement. cloudflared makes outbound
connections on TCP/UDP 7844 to Cloudflare, so no router port-forward is needed.
If your tunnel's **Public Hostname** points at `http://localhost:8088`,
`deploy/cloudflared/entrypoint.sh` bridges that to `web:8080` inside the
container. Pointing it at `http://web:8080` directly is preferred; the bridge
then simply stays unused.

If the dashboard route is currently `http://localhost:80`, either change it to
`http://web:8080`, or set `WEB_HOST_PORT=80` and run cloudflared on the host with
`http://localhost:80`. The compose connector listens on `127.0.0.1:8088` inside
its own container and bridges to `web:8080`. The container mode is preferred because it survives host
reboots with `restart: unless-stopped`.

## First deployment

1. Copy the real credentials into `.env` (never commit it):

   ```
   cp .env.example .env
   # set JWT_SECRET, ADMIN_EMAIL, ADMIN_PASSWORD, BOT_TOKEN, BOT_API_TOKEN,
   # LLM_API_KEY, CLOUDFLARE_TUNNEL_TOKEN
   ```

   `ADMIN_PASSWORD` must be set before the first start. The API creates the
   owner once, then ignores the bootstrap password.

2. Build and start:

   ```powershell
   docker compose up -d --build
   docker compose ps
   docker compose logs -f api
   ```

3. Verify locally:

   ```powershell
   Invoke-RestMethod http://localhost:8088/healthz
   Start-Process http://localhost:8088
   ```

   Login with `ADMIN_EMAIL` / `ADMIN_PASSWORD`. With `SEED_ON_EMPTY=true` the
   API imports the fictional demo ledger (`seed/ledger.json`) into an empty
   database; keep it `false` for real use.

4. Verify the tunnel can reach the frontend:

   ```powershell
   docker run --rm --network wallt_wallt curlimages/curl -fsS http://web:8080/healthz
   docker compose logs --tail=50 cloudflared
   ```

5. Check `https://<your-hostname>`. If it returns 502/1033, fix the Public
   Hostname service target in Cloudflare to `http://web:8080`.

6. Link Telegram: Settings → Telegram → Generate link code → send
   `/link <code>` to the bot. No chat IDs need to be pre-configured.

## Data, backup and moving to another environment

Everything stateful is in the `wallt-data` volume:

- `/data/wallt.db` — SQLite database (WAL mode)
- `/data/uploads/` — bill/screenshot attachments
- `/data/backups/` — optional API-created snapshots

Daily copies (kept 14 days) with the `ops` profile:

```powershell
docker compose --profile ops up -d backup
.\scripts\backup.ps1
```

Manual backup:

```powershell
.\scripts\backup.ps1
# or, for a consistent SQLite file:
docker run --rm -v wallt_wallt-data:/data -v "%CD%\backups:/backups" alpine:3.22 `
  sh -c "apk add --no-cache sqlite >/dev/null && sqlite3 /data/wallt.db \".backup '/backups/manual.db'\""
```

Restore:

```powershell
docker compose stop api bot
docker run --rm -v wallt_wallt-data:/data -v "%CD%\backups:/backups" alpine:3.22 `
  sh -c "apk add --no-cache sqlite >/dev/null && sqlite3 /backups/manual.db \".restore '/data/wallt.db'\""
docker compose start api bot
```

Move to another host: copy `.env` (or re-create it), `docker compose.yml`, the
images (or rebuild), the `wallt-data` volume/backup, and `deploy/`; then
`docker compose up -d`. JSON export is available at `GET /api/export`.

## Environment notes

- `COOKIE_SECURE=auto` sets Secure when the tunnel forwards `X-Forwarded-Proto:
  https`; local `http://localhost:8088` still works. Use `false` only for a
  plain-HTTP deployment, or `true` to force Secure everywhere.
- `TZ=Asia/Jakarta` makes "today", calendar and bill due dates match WIB.
- `SEED_ON_EMPTY=false` (default in `.env.example`) keeps a new database empty.
  `true` (used by `.env.demo`) imports the fictional demo ledger when there are
  zero transactions.
- `LLM_*` can be blank; the bot and web fall back to the deterministic
  Indonesian parser. `LLM_VISION_MODEL=PaddleOCR-VL` is used for screenshots,
  then `LLM_MODEL` structures the OCR text.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| `web` unhealthy | `docker compose logs web`; ensure `nginx.conf` has `/healthz`. |
| API unhealthy | check `/data` permissions and `JWT_SECRET` length; `docker compose logs api`. |
| Tunnel 502 | route target must be `http://web:8080`; test with curlimages/curl on the `wallt` network. |
| Bot not replying | check `BOT_TOKEN`, `docker compose logs bot`; Telegram must be reachable from the host. |
| LLM 401 | rotate `LLM_API_KEY`; verify `/v1/models` works. |
| Image scan findings | see `docs/SECURITY.md`. |
