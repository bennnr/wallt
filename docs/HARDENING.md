# Host hardening checklist

wallt itself exposes no inbound port: `web` is published on `127.0.0.1` only
and the Cloudflare connector dials out. The host is the remaining attack
surface. A baseline for a small Debian/Ubuntu VPS:

## SSH

- Install your public key, test a second session with it, then set in
  `/etc/ssh/sshd_config.d/00-hardening.conf`:

  ```
  PasswordAuthentication no
  KbdInteractiveAuthentication no
  PermitRootLogin prohibit-password
  MaxAuthTries 3
  LoginGraceTime 20
  X11Forwarding no
  AllowAgentForwarding no
  ```

  Validate with `sshd -t`, then `systemctl reload ssh` without closing your
  current session.
- Add `fail2ban` (with your own IP in `ignoreip`), or restrict port 22 to your
  IP range in the cloud provider's firewall/security group.

## Firewall

```bash
ufw default deny incoming
ufw default allow outgoing
ufw default allow routed      # Docker forwarding
ufw allow 22/tcp
ufw enable
```

Confirm with `ss -tlnp` that only `:22` and `127.0.0.1:8088` are listening.

## Updates and kernel

- Enable `unattended-upgrades` for security updates and reboot after kernel
  updates.
- Sysctl baseline in `/etc/sysctl.d/99-hardening.conf`: `kernel.dmesg_restrict=1`,
  `kernel.kptr_restrict=2`, `fs.protected_symlinks=1`, `fs.protected_hardlinks=1`,
  `net.ipv4.tcp_syncookies=1`, redirects/source-route off, `log_martians=1`.

## Application

- `chmod 600 .env`; keep tokens out of shell history and process arguments
  where possible.
- Put Cloudflare Access or a WAF rule in front of the web UI.
- Run `scripts/scan.sh` (Trivy) after every base-image bump and record
  accepted findings in `docs/SECURITY.md`.
- Schedule backups: `docker compose --profile ops up -d backup`.
