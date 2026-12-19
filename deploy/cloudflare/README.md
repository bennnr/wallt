# Cloudflare Tunnel for wallt

A tunnel token (`CLOUDFLARE_TUNNEL_TOKEN`) authenticates the connector; it does
**not** define the public hostname. The hostname route lives in the Cloudflare
Zero Trust dashboard (or in a locally managed `config.yml`).

## Recommended: dashboard-managed tunnel + compose connector

1. Zero Trust → Networks → Tunnels → Create a tunnel (Cloudflared) and copy its
   token into `.env` as `CLOUDFLARE_TUNNEL_TOKEN`.
2. In the tunnel's **Public Hostname** tab add:
   - Subdomain: `wallt`
   - Domain: `example.com` (a zone in your Cloudflare account)
   - Path: (empty)
   - Service: `HTTP`
   - URL: `web:8080`
3. DNS: the dashboard creates a proxied `CNAME` for `wallt.example.com` to
   `<tunnel-id>.cfargotunnel.com`.
4. Run the connector:

   ```bash
   docker compose up -d cloudflared
   docker compose logs -f cloudflared
   ```

5. Verify from another container on the same network:

   ```bash
   docker run --rm --network wallt_wallt curlimages/curl -fsS http://web:8080/healthz
   ```

Why `web:8080` and not `localhost:80`: the connector is a container, so
`localhost` is the connector itself. Compose DNS resolves `web` to the nginx
container. If your route already points at `http://localhost:8088`, it still
works: the connector entrypoint starts a socat bridge on port 8088 that forwards
to `web:8080`. If you run cloudflared on the host instead, use
`http://127.0.0.1:8088` (the published host port).

## Locally managed config (alternative)

If you use `cloudflared tunnel run --config config.yml`, start from
`config.example.yml`:

```yaml
tunnel: <TUNNEL_ID>
credentials-file: /etc/cloudflared/<TUNNEL_ID>.json
ingress:
  - hostname: wallt.example.com
    service: http://web:8080
    originRequest:
      connectTimeout: 10s
      noTLSVerify: false
  - service: http_status:404
```

Then run:

```bash
docker compose run --rm -v "$PWD/deploy/cloudflare:/etc/cloudflared:ro" cloudflared \
  tunnel --config /etc/cloudflared/config.yml run
```

Do not commit `config.yml` or the credentials JSON (both are gitignored).

## Checklist

- [ ] Public hostname → `http://web:8080`
- [ ] DNS CNAME exists and is proxied
- [ ] `cloudflared` container logs show "Registered tunnel connection"
- [ ] `https://<your-hostname>/healthz` returns `{"status":"ok"}`
- [ ] `COOKIE_SECURE=true` (or `auto`) for HTTPS
- [ ] Consider Cloudflare Access in front of the admin UI
- [ ] No inbound firewall port is needed; only outbound 7844
