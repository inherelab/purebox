# Quick Start

## Docker Compose Deployment

### Prerequisites

- Linux host (Ubuntu 22.04+ / Debian 12+)
- Docker Engine 28+, Docker Compose v2
- At least one egress IP (proxy server)

### 1. One-line Install (no clone required)

Run on the host:

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | bash
```

The installer downloads `docker-compose.yml` and `setup-env.sh` to `~/.purebox-server` (override with `PUREBOX_HOME`), generates `.env`, pulls images and starts the services. `setup-env.sh` generates a 20-character admin password and a 48-character JWT secret. To install a specific release:

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | PUREBOX_REF=v4.2.22 bash
```

It uses the embedded SQLite single-file database with zero configuration and `/data` persistence managed by Docker Compose.

::: warning Important
The script displays the admin password once. Save it immediately.
:::

### 2. Manual Service Control

From the install directory:

```bash
cd ~/.purebox-server
docker compose pull
docker compose up -d
```

If prebuilt images are unavailable, build from source:

```bash
docker compose -f docker-compose.yml -f docker-compose.build.yaml --profile build-only build --no-cache
docker compose -f docker-compose.yml -f docker-compose.build.yaml up -d --force-recreate
```

### 3. Verify

```bash
curl http://127.0.0.1:8080/healthz
# {"status":"ok","checks":{"database":"ok","agent":"ok"}}
```

Service endpoints:

- **API**: `http://YOUR_HOST:8080`
- **Admin dashboard (embedded)**: `http://YOUR_HOST:8080`
- **SSH proxy**: `YOUR_HOST:2222`

## Provisioning Users

Full workflow: **login → add egress IP → create user → create host & bind → send connection command**.

### 1. Get Admin Token

Log in via the admin dashboard or use the API:

```bash
TOKEN=$(curl -s -X POST http://YOUR_HOST:8080/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"your-admin-password"}' | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
```

### 2. Add Egress IP

Egress IPs use sing-box tun full-tunnel mode. Set `tunnel_type` to `proxy` and configure the upstream in `proxy_config`.

Supports 6 protocols: SOCKS5, VMess, VLESS, Shadowsocks, Trojan, HTTP.

```bash
# Shadowsocks
curl -s -X POST http://YOUR_HOST:8080/v1/admin/egress-ips \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "label": "jp-ss-01",
    "ip_address": "198.51.100.5",
    "tunnel_type": "proxy",
    "provider": "manual",
    "proxy_config": {
      "type": "shadowsocks",
      "server": "198.51.100.5",
      "server_port": 8388,
      "method": "aes-256-gcm",
      "password": "your-ss-password"
    }
  }'
```

```bash
# SOCKS5
curl -s -X POST http://YOUR_HOST:8080/v1/admin/egress-ips \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "label": "us-socks-01",
    "ip_address": "192.0.2.50",
    "tunnel_type": "proxy",
    "provider": "manual",
    "proxy_config": {
      "type": "socks",
      "server": "192.0.2.50",
      "server_port": 1080,
      "username": "user",
      "password": "pass"
    }
  }'
```

Test egress IP connectivity:

```bash
curl -s -X POST http://YOUR_HOST:8080/v1/admin/egress-ips/{ipID}/test \
  -H "Authorization: Bearer $TOKEN"
```

The test result covers connectivity, exit IP match, and DNS leak detection.

### 3. Create User

```bash
curl -s -X POST http://YOUR_HOST:8080/v1/admin/users \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "username": "zhangsan",
    "password": "initial-password-for-user",
    "expires_at": "2026-12-31T23:59:59Z"
  }'
```

### 4. Create Host & Bind Egress IP

```bash
# Create host
curl -s -X POST http://YOUR_HOST:8080/v1/admin/hosts \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"user_id": "user-uuid"}'

# Bind egress IP
curl -s -X POST http://YOUR_HOST:8080/v1/admin/bindings \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"host_id": "host-uuid", "egress_ip_id": "egress-ip-uuid"}'
```

::: tip
A host requires at least one bound egress IP to start.
:::

### 5. Send Connection Info

After the host is created and the task shows the container is ready, copy the connection command from the host detail page in the admin dashboard.

**Option A: curl + SSH**

Send this command to the user (replace `YOUR_HOST` and `SHORT_ID`):

```bash
curl -sSf http://YOUR_HOST/entry/SHORT_ID | bash
```

Or use the bootstrap flow (user enters their username):

```bash
curl -sSf http://YOUR_HOST:8080/v1/bootstrap/script | bash
```

**Option B: purebox CLI (recommended)**

In addition to the `curl` command above, share these three values:

| Field | Description |
|-------|-------------|
| **Gateway URL** | Public HTTPS address of the control plane, e.g. `https://gw.example.com` |
| **Short ID** | Host short ID from the host detail page |
| **Password** | The user's password set in the admin dashboard |

After installing `purebox` and running `init` with those values, the user runs `purebox` from their project directory. The current directory is mounted at the same path inside the container via sshfs.

## User Access

### purebox CLI (recommended)

#### Install

**One-liner:**

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/scripts/install.sh | bash
```

Also available from [Releases](https://github.com/inherelab/purebox/releases) or `go build ./cmd/purebox`.

#### First-time Setup

```bash
purebox init
```

Follow the prompts to enter gateway URL, Short ID, and password. Writes to `~/.purebox/config.yaml`.

Or use flags or environment variables:

```bash
purebox init --gateway https://gw.example.com --short-id abc123 --password your-password

export PUREBOX_GATEWAY=https://gw.example.com
export PUREBOX_SHORT_ID=abc123
export PUREBOX_PASSWORD=your-password
purebox init
```

#### Daily Use

```bash
cd ~/your-project
alias claude=purebox

purebox
purebox -p "refactor this function"
```

**Session management:**

```bash
purebox                  # default: attach existing session
purebox --new-session    # create a new isolated session
purebox --take-over      # take over primary session, detach others
purebox sessions         # list current sessions
```

**Mount modes:**

```bash
purebox --mount-mode=auto         # default: HotSync preferred, falls back to SSHFS
purebox --mount-mode=full         # HotSync + SSHFS dual-track
purebox --mount-mode=sshfs-only   # SSHFS only
```

**Self-checks and troubleshooting:**

```bash
purebox doctor                     # full five-domain check
purebox doctor mount --fix         # mount check with auto-repair
purebox explain MOUNT_SSHFS_DISCONNECTED  # error code lookup
purebox env check                  # verify remote timezone, egress IP, FUSE, etc.
```

**Common config (`~/.purebox/config.yaml`):**

- `proxy_commands` — commands to run on the host (default `["git"]`); set to `[]` to disable
- `hot_sync_max_file_mb` — per-file throttling threshold (default 50MB)
- `PUREBOX_NO_PROMOTION=1` — disable cold-file read promotion

### curl + SSH Access

Run the command your admin provided:

```bash
curl -sSf http://YOUR_HOST/entry/abc123 | bash
```

Enter your password, wait for the container to be ready, and you will be connected via SSH automatically.

### Pre-installed Tools

| Tool | Description |
|------|-------------|
| **Claude Code** | Run `claude` in terminal |
| **KasmVNC + Chromium** | Browser desktop via admin dashboard |
| **Git / tmux / zsh** | Common dev tools |
| **Node.js** | JavaScript runtime |

### Using Claude Code

Once inside the container:

```bash
claude
```

All Claude API requests are automatically routed through the egress IP. No proxy configuration needed.

### Reconnecting

If SSH disconnects, re-run the same `curl` command to reconnect. The container keeps running.

### Rebuilding

Click "Rebuild" in the admin dashboard to reset the environment. Home directory data is preserved.

## Source Development

For contributing or customizing, set up a local dev environment as follows.

### 1. Install Dependencies

- Go 1.25.7+
- Node.js 20+ (recommend enabling `corepack`)
- pnpm 10+
- Docker Engine + Docker Compose v2
- GNU Make

### 2. Set Up

```bash
git clone https://github.com/inherelab/purebox.git
cd cloud-cli-proxy

make setup    # install frontend deps, generate .env
make dev      # backend + frontend hot reload
```

After startup:

- Admin frontend: `http://localhost:2568`
- Control Plane API: `http://127.0.0.1:8080`

### 3. Verify

```bash
curl http://127.0.0.1:8080/healthz
make test
```

### Common Commands

```bash
make dev-api   # backend only
make dev-web   # frontend only
make help      # list all commands
```

## Next Steps

- [Deployment Guide](./deployment) — systemd native deployment
- [Configuration](./configuration) — environment variables and networking
- [Architecture](./architecture) — system design and project structure
- [API Reference](../reference/api) — full Admin API docs
- [FAQ & Troubleshooting](../reference/faq) — common issues and recovery
