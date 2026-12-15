---
name: deploy-xpense
description: Deploy, update, back up or troubleshoot the XPense personal finance app from this repository, locally or on a server, with Docker (preferred) or as a bare binary, optionally behind automatic HTTPS. Use when the user asks to run, install, deploy, host, put on a server, update, migrate or fix XPense.
---

# Deploy XPense

XPense is one Go binary with an embedded-in-image React frontend and a single SQLite file. The repository ships everything needed: `Dockerfile`, `docker-compose.yml` (with an optional Caddy service for HTTPS), `deploy/Caddyfile`, and the scripts in this skill.

Talk to the user in their language. Act yourself; ask only for what you cannot decide.

## 1. Clarify the target (ask once, all together)

- **Where:** this machine, or a remote server (then you need SSH access: `ssh user@host`)?
- **Who opens it:** only this computer, the home network, or the internet?
- **Domain** (internet only): a domain or subdomain whose DNS A/AAAA record points to the server, for automatic HTTPS. Without a domain, offer plain HTTP on a port only for local or trusted networks.

Defaults when the user does not care: Docker, port 8080, setup token on, no domain.

## 2. Check prerequisites

```sh
docker --version && docker compose version
```

If Docker is missing, install it with the user's consent (Linux: `curl -fsSL https://get.docker.com | sh`, then add the user to the `docker` group or use `sudo`; macOS/Windows: Docker Desktop, which the user installs). If Docker cannot be used, follow `references/without-docker.md` instead of steps 3-5.

On a remote server, clone first:

```sh
git clone <repo-url> xpense && cd xpense
```

## 3. Deploy

Run from the repository root:

| Situation | Command |
|---|---|
| This computer only | `sh skills/deploy-xpense/scripts/deploy.sh --local-only` |
| Home network / server without domain | `sh skills/deploy-xpense/scripts/deploy.sh` |
| Internet with HTTPS | `sh skills/deploy-xpense/scripts/deploy.sh --domain money.example.com` |
| Port 8080 is busy | add `--port 8090` |

The script is idempotent. It:

1. creates `.env` (mode 600) with a random `XPENSE_SETUP_TOKEN` if there is none, and never overwrites an existing token;
2. with `--domain`: sets `XPENSE_DOMAIN`, `COMPOSE_PROFILES=https`, `XPENSE_TRUST_PROXY=1` and binds the app port to `127.0.0.1` so only Caddy is exposed;
3. runs `docker compose up -d --build`;
4. runs `verify.sh`, which waits for `/api/health` and prints `XPENSE_URL`, `SETUP_REQUIRED` and, while the account is not created yet, `XPENSE_SETUP_TOKEN`.

For HTTPS, ports 80 and 443 must be open in the firewall (`sudo ufw allow 80,443/tcp` on Ubuntu) and DNS must already point to the server; Caddy gets the certificate on its own.

## In-app updates

On a Linux server with systemd, always enable them after the first deploy (asks for sudo):

```sh
sudo sh deploy/updater/install.sh
```

This installs `xpense-updater` units that run as the user owning the clone (that user must be in the `docker` group). «Управление → Обновление» in the app (visible to the administrator only) checks GitHub and updates with one button: the app only drops a request file into `deploy/state/in`; the host script does `git merge --ff-only`, rebuilds, restarts, and rolls back if the new version fails. The app has no access to Docker. A snapshot of all databases is saved to `/data/backups` (last 5) before each update.

The clone must have an `origin` it can fetch without a password and no local changes to tracked files. Logs: `journalctl -u xpense-updater`.

## 4. Hand over to the user

Tell the user, briefly:

- the URL to open;
- that on first visit they enter their name and phone number and set a password, or choose a TOTP authenticator instead (Google Authenticator, Yandex Key, Aegis, 1Password…): scan the QR code and confirm with a 6-digit code;
- the setup token from the script output: the setup screen asks for it. Show it once, in the chat only. Never commit `.env` or paste the token anywhere else.

You cannot finish the account setup for them: it needs their phone and authenticator.

The first account becomes the administrator. Other people (family, friends) join only by invite links: the admin creates them in «Управление», any user can invite into their family from «Семья». Each user gets a separate budget; a family shares one budget and one AI assistant. Data lives in the `xpense-data` volume as `/data/xpense.db` plus `/data/budgets/*.db`: back up the whole `/data` directory.

## 5. Verify

```sh
sh skills/deploy-xpense/scripts/verify.sh
docker compose ps
```

Healthy means: `/api/health` answers, `docker compose ps` shows `xpense` as running (and `caddy` with HTTPS), and the URL opens a page titled XPense.

## Operations

| Task | Command |
|---|---|
| Update to the latest code | «Управление → Обновление» in the app (administrator), or `git pull && sh skills/deploy-xpense/scripts/deploy.sh` (data stays in the `xpense-data` volume; migrations run on start) |
| Logs | `docker compose logs -f xpense` |
| Stop / start | `docker compose stop` / `docker compose start` |
| File backup | `docker compose stop xpense && docker compose cp xpense:/data ./xpense-backup && docker compose start xpense` (copies `xpense.db` and every budget in `budgets/`), or Settings → «Выгрузить базу» per budget in the app |
| Move data from another install | In the app: Settings → «Выгрузить базу» on the old one, «Загрузить базу» on the new one. Login and AI key are not transferred |
| Forgot password or lost authenticator | Regular users: the admin uses Управление → «Сбросить вход» and sends them the link. The admin: `docker compose exec xpense /app/xpense reset-auth` (data is kept; the next visit sets a new password or authenticator for the admin, with the setup token) |

## Configuration

All settings live in `.env` next to `docker-compose.yml` (see `.env.example`):

| Variable | Meaning |
|---|---|
| `XPENSE_SETUP_TOKEN` | Required to create the account. Keep it set on any reachable server |
| `XPENSE_PORT`, `XPENSE_BIND` | Published port and interface (`127.0.0.1` = only this machine or the local proxy) |
| `XPENSE_DOMAIN`, `COMPOSE_PROFILES=https` | Enables the bundled Caddy with automatic HTTPS |
| `XPENSE_TRUST_PROXY` | `1` only behind a reverse proxy; the client IP is taken from the last `X-Forwarded-For` hop |
| `TZ` | Time zone for dates, e.g. `Europe/Moscow` |

After editing `.env`, apply with `docker compose up -d`.

Using an existing reverse proxy (nginx, Traefik, a host Caddy) instead of the bundled one: deploy with `--local-only`, set `XPENSE_TRUST_PROXY=1`, and proxy the domain to `127.0.0.1:$XPENSE_PORT`.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `port is already allocated` | Re-run deploy with `--port <free port>` |
| Health check times out | `docker compose logs --tail 100 xpense`; a build failure shows in `docker compose up` output |
| HTTPS does not work | `docker compose logs caddy`: usually DNS not pointing to the server yet, or ports 80/443 closed |
| «слишком много неудачных попыток» on login | Wait 15 minutes; wrong codes are rate-limited. Check the phone's clock is automatic |
| Setup screen does not ask for a token / anyone could register | `XPENSE_SETUP_TOKEN` is empty: set it in `.env`, `docker compose up -d` |
| Login works over HTTP but session drops behind a proxy | The proxy must send `X-Forwarded-Proto: https` |

## Rules

- Never delete the `xpense-data` volume, `data/` or any `*.db` file, and never run `docker compose down -v`, unless the user explicitly asks to wipe their data.
- Never run `reset-auth` without the user asking for it.
- Never expose XPense to the internet without `XPENSE_SETUP_TOKEN`, and prefer HTTPS with a domain.
- Never commit `.env`, database files or backups; they are git-ignored.
- Ask before installing system packages, opening firewall ports or changing DNS.
