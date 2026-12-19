#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
mkdir -p docs/reports

if [[ "${SKIP_BUILD:-0}" != "1" ]]; then
  docker compose build api web bot
fi

failed=0
for image in wallt-api:local wallt-web:local wallt-bot:local wallt-cloudflared:local alpine:3.22; do
  safe="${image//[:\\/]/-}"
  echo "Scanning $image ..."
  docker run --rm \
    -v /var/run/docker.sock:/var/run/docker.sock:ro \
    aquasec/trivy:latest image \
    --severity HIGH,CRITICAL --no-progress \
    --format table "$image" 2>&1 | tee "docs/reports/trivy-$safe.txt" || failed=1

  docker run --rm \
    -v /var/run/docker.sock:/var/run/docker.sock:ro \
    aquasec/trivy:latest image \
    --severity HIGH,CRITICAL --no-progress --format json \
    --output /tmp/trivy.json "$image" >/dev/null 2>&1 || true
done

docker run --rm \
  -v "$ROOT:/work:ro" \
  aquasec/trivy:latest fs \
  --scanners vuln,secret,misconfig --severity HIGH,CRITICAL --no-progress \
  --skip-dirs /work/web/node_modules --skip-dirs /work/web/dist --skip-dirs /work/.tmp \
  /work 2>&1 | tee docs/reports/trivy-fs.txt || failed=1

if [[ "${FAIL_ON_FINDINGS:-0}" == "1" && "$failed" != "0" ]]; then
  echo "HIGH/CRITICAL findings remain. See docs/reports and docs/SECURITY.md." >&2
  exit 1
fi
echo "Scan complete. Reports: docs/reports"
