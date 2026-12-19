#!/bin/sh
set -eu
( socat TCP4-LISTEN:8088,fork,reuseaddr TCP:web:8080 >/tmp/socat4.log 2>&1 || true ) &
( socat TCP6-LISTEN:8088,fork,reuseaddr TCP:web:8080 >/tmp/socat6.log 2>&1 || true ) &
exec cloudflared --no-autoupdate "$@"
