# Running XPense without Docker

Use this only when Docker is not available or the user explicitly asks for a bare-metal install.

## Build

Requirements: Go 1.26+, Node 22+, npm, git.

```sh
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o xpense ./cmd/xpense
```

The result is one static binary `./xpense` plus the built frontend in `web/dist`.

## Install as a systemd service (Linux)

```sh
sudo useradd --system --home /var/lib/xpense --shell /usr/sbin/nologin xpense
sudo install -d -o xpense -g xpense -m 700 /var/lib/xpense
sudo install -d /opt/xpense
sudo install -m 755 xpense /opt/xpense/xpense
sudo cp -r web/dist /opt/xpense/web
TOKEN=$(openssl rand -hex 24)
printf 'XPENSE_SETUP_TOKEN=%s\n' "$TOKEN" | sudo tee /etc/xpense.env >/dev/null
sudo chmod 600 /etc/xpense.env
```

`/etc/systemd/system/xpense.service`:

```ini
[Unit]
Description=XPense
After=network-online.target
Wants=network-online.target

[Service]
User=xpense
Group=xpense
EnvironmentFile=/etc/xpense.env
Environment=XPENSE_ADDR=127.0.0.1:8080
Environment=XPENSE_DB=/var/lib/xpense/xpense.db
Environment=XPENSE_STATIC=/opt/xpense/web
ExecStart=/opt/xpense/xpense
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/var/lib/xpense
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now xpense
curl -fsS http://127.0.0.1:8080/api/health
```

## HTTPS

Put any reverse proxy in front and add `Environment=XPENSE_TRUST_PROXY=1` to the unit. With Caddy installed from the distro packages, `/etc/caddy/Caddyfile`:

```
money.example.com {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8080
}
```

`sudo systemctl reload caddy`. For nginx, set `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;` and `proxy_set_header X-Forwarded-Proto $scheme;`, and get a certificate with certbot.

## Update

```sh
git pull
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o xpense ./cmd/xpense
sudo install -m 755 xpense /opt/xpense/xpense
sudo rm -rf /opt/xpense/web && sudo cp -r web/dist /opt/xpense/web
sudo systemctl restart xpense
```

Migrations run automatically on start.

## Reset login

```sh
sudo -u xpense env XPENSE_DB=/var/lib/xpense/xpense.db /opt/xpense/xpense reset-auth
```
