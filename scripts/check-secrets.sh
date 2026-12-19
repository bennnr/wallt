#!/usr/bin/env bash
# Secret guard: blocks commits and pushes that would publish secrets, private
# files or identifying strings. This repository is public.
#
#   scripts/check-secrets.sh staged   # pre-commit hook: staged changes
#   scripts/check-secrets.sh push     # pre-push hook: commits being pushed
#   scripts/check-secrets.sh all      # every tracked file in the working tree
#
# Forbidden content comes from:
#   - every value in .env (8+ chars) that is not also in .env.example/.env.demo
#   - each line of private/denylist.txt (case-insensitive; gitignored)
#   - common token formats (GitHub, OpenAI-style, Telegram, JWT/Cloudflare,
#     AWS, private keys)
# Findings name the file and the rule only; secret values are never printed.
set -euo pipefail

mode="${1:-staged}"
root="$(git rev-parse --show-toplevel)"
cd "$root"

tmp="$(mktemp -d)"
chmod 700 "$tmp"
trap 'rm -rf "$tmp"' EXIT

# A linked worktree has no .env or private/ of its own: also read them from the
# main checkout so the guard is just as strict there.
main_root="$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"
config_dirs=("$root")
[ "$main_root" != "$root" ] && config_dirs+=("$main_root")

: > "$tmp/env"
: > "$tmp/deny"
for dir in "${config_dirs[@]}"; do
  if [ -f "$dir/.env" ]; then
    while IFS= read -r line || [ -n "$line" ]; do
      line="${line%$'\r'}"
      case "$line" in '' | '#'*) continue ;; esac
      value="${line#*=}"
      value="${value%\"}"; value="${value#\"}"
      value="${value%\'}"; value="${value#\'}"
      [ "${#value}" -ge 8 ] || continue
      if grep -qF -- "$value" .env.example .env.demo 2>/dev/null; then continue; fi
      printf '%s\n' "$value" >> "$tmp/env"
    done < "$dir/.env"
  fi
  if [ -f "$dir/private/denylist.txt" ]; then
    grep -vE '^[[:space:]]*(#|$)' "$dir/private/denylist.txt" | sed 's/[[:space:]]*$//' | grep -v '^$' >> "$tmp/deny" || true
  fi
done

cat > "$tmp/patterns" <<'EOF'
ghp_[A-Za-z0-9]{30,}
github_pat_[A-Za-z0-9_]{40,}
(^|[^A-Za-z0-9])sk-[A-Za-z0-9_-]{24,}
(^|[^0-9])[0-9]{8,10}:[A-Za-z0-9_-]{35}
(^|[^A-Za-z0-9+/])eyJ[A-Za-z0-9_-]{40,}
-----BEGIN [A-Z ]*PRIVATE KEY-----
AKIA[0-9A-Z]{16}
EOF

added_lines() { awk '/^\+\+\+ /{ f = substr($0, 7); next } /^\+/{ print f "\t" substr($0, 2) }'; }

: > "$tmp/paths"
: > "$tmp/added"
case "$mode" in
  staged)
    git diff --cached --name-only --diff-filter=ACMR > "$tmp/paths"
    git diff --cached -U0 --no-color --diff-filter=ACMR | added_lines > "$tmp/added"
    ;;
  push)
    while read -r _lref lsha _rref rsha; do
      case "$lsha" in *[!0]*) ;; *) continue ;; esac
      case "$rsha" in
        *[!0]*) if git cat-file -e "$rsha^{commit}" 2>/dev/null; then range=("$rsha..$lsha"); else range=("$lsha" --not --remotes); fi ;;
        *) range=("$lsha" --not --remotes) ;;
      esac
      git log --format= --name-only --diff-filter=ACMR "${range[@]}" >> "$tmp/paths"
      git log -p -U0 --no-color --format= --diff-filter=ACMR "${range[@]}" | added_lines >> "$tmp/added"
    done
    ;;
  all)
    git ls-files > "$tmp/paths"
    while IFS= read -r f; do
      if [ -f "$f" ] && grep -Iq . "$f" 2>/dev/null; then awk -v p="$f" '{ print p "\t" $0 }' "$f"; fi
    done < "$tmp/paths" > "$tmp/added"
    ;;
  *)
    echo "usage: $0 staged|push|all" >&2
    exit 2
    ;;
esac

fail=0
report() { echo "  BLOCKED: $1" >&2; fail=1; }

path_re='^(\.env|\.env\..*|private/.*|import/.*|history/.*|list|.*\.(db|db-wal|db-shm|sqlite|sqlite3|pem|key|p12)|(.*/)?(uploads|backups)/.*|deploy/cloudflare/(credentials\.json|config\.yml)|(.*/)?id_(rsa|ecdsa|ed25519)(\.pub)?)$'
bad_paths="$(sort -u "$tmp/paths" | grep -E "$path_re" | grep -vxE '\.env\.(example|demo)' || true)"
if [ -n "$bad_paths" ]; then
  while IFS= read -r p; do report "$p is a private file (secrets/data belong in .env or private/)"; done <<< "$bad_paths"
fi

scan() {
  local flags="$1" patterns="$2" label="$3" hits
  [ -s "$patterns" ] || return 0
  hits="$(grep $flags -f "$patterns" "$tmp/added" | cut -f1 | sort -u || true)"
  if [ -n "$hits" ]; then
    while IFS= read -r p; do report "$p contains $label"; done <<< "$hits"
  fi
}
scan -F "$tmp/env" "a value from .env"
scan -iF "$tmp/deny" "an entry from private/denylist.txt"
scan -E "$tmp/patterns" "something that looks like a token or private key"

if [ "$fail" -ne 0 ]; then
  echo "secret guard: refused ($mode). Remove the items above; keep secrets in .env and private data in private/." >&2
  echo "If a real secret was already pushed, rotate it first." >&2
  exit 1
fi
echo "secret guard: ok ($mode)" >&2
