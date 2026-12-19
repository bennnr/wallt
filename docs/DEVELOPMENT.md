# Development workflow

The production checkout is a normal git working copy of this repository. Code
goes to GitHub; secrets and real data never do.

```
/opt/wallt/            git working copy (public code)
├── .env               real secrets            gitignored, never pushed
├── private/           real data, host notes   gitignored, never pushed
│   └── denylist.txt   strings the guard must block (domain, IP, names…)
└── wallt-data volume  database and uploads    lives in Docker, not in git
```

## One-time setup per clone

```bash
make hooks          # git config core.hooksPath .githooks
mkdir -p private && chmod 700 private
$EDITOR private/denylist.txt   # one string per line: your domain, server IP,
                               # tunnel ID, bot name, personal labels
```

## Building a feature

```bash
cd /opt/wallt
git pull                                   # start from the published state
git switch -c feature/budget-alerts        # optional: work on a branch

# edit code …

make test                                  # Go tests (API + bot)
docker run --rm -v "$PWD/web:/src:ro" node:22-alpine \
  sh -c "cp -r /src /w && cd /w && npm ci && npm test && npm run build"

docker compose up -d --build api web       # deploy to production
docker compose ps                          # wait for "healthy"

make check                                 # secret guard over the whole tree
git add -A
git commit -m "Add budget alerts"          # pre-commit hook scans the change
git switch main && git merge feature/budget-alerts   # if you used a branch
make push GIT_TOKEN_FILE=/root/gh          # pre-push hook scans again, then pushes
```

Deploy only what changed: `api`, `web`, `bot` or `cloudflared`. The web image
gets `PUBLIC_BASE_URL` from `.env` at build time, so the real URL is never
written into the repository.

## What the secret guard blocks

`scripts/check-secrets.sh` runs on every commit (`staged`) and push (`push`),
and on demand with `make check` (`all`). It refuses:

- private paths: `.env`, `private/`, `import/`, `history/`, `*.db`, uploads,
  backups, tunnel credentials, private keys
- any value from `.env` that is at least 8 characters long (unless it also
  appears in `.env.example` / `.env.demo`)
- any line of `private/denylist.txt` (case-insensitive)
- token-shaped strings: GitHub, OpenAI-style `sk-…`, Telegram bot tokens,
  JWT/Cloudflare tokens, AWS keys, PEM private keys

Findings name the file and the rule, never the secret. GitHub's secret
scanning with push protection is the server-side backstop for known token
formats.

## When the guard refuses

1. Remove the value from the file (move it to `.env`, or the file to
   `private/`).
2. `git add -A && git commit` again.
3. If the secret was already pushed, rotate it first (see
   `docs/SECURITY.md`), then remove it from history.

Never bypass the hooks with `--no-verify`.

## Demo data

Change demo data only through `tools/make_demo_seed.py`, then run
`python3 tools/verify_seed.py`. Production keeps `SEED_ON_EMPTY=false`, so the
demo ledger is never imported into a real database.

## Rolling back

```bash
git log --oneline                 # find the last good commit
git revert <bad-commit>           # or: git checkout <good-commit> -- server web bot
docker compose up -d --build api web
```
