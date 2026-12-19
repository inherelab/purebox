<div align="center">

<img src="docs/public/logo.svg" width="88" height="88" alt="Purebox" />

# Purebox

**Reproducible, strongly isolated clean container hosts. One command to create a development environment with its own egress IP, SSH and remote desktop.**

[![CI](https://github.com/inherelab/purebox/actions/workflows/ci.yml/badge.svg)](https://github.com/inherelab/purebox/actions/workflows/ci.yml)
[![Images](https://github.com/inherelab/purebox/actions/workflows/build-images.yml/badge.svg)](https://github.com/inherelab/purebox/actions/workflows/build-images.yml)
[![Release](https://img.shields.io/github/v/release/inherelab/purebox)](https://github.com/inherelab/purebox/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[中文](README.md) | [Docs](https://inherelab.github.io/purebox/en/)

</div>

---

## What is Purebox?

Purebox is a self-hosted container host platform. It packages a clean, network-isolated, disposable development machine into a Docker container managed from a browser dashboard.

Every host container has:

- A dedicated bound egress IP; all HTTP, DNS and WebRTC traffic goes through a sing-box tunnel
- nftables default-deny outbound rules, local DNS locking and IPv6 disabled
- A persistent `/workspace` home and configurable host bind mounts
- SSH access and a browser remote desktop (KasmVNC + Chromium)
- A read-only environment check that shows whether the host environment is clean and consistent

Purebox focuses on **clean, isolated, reproducible environments**, not on wrapping one specific tool. Claude Code and other AI coding CLIs are just one optional workload that can be installed on demand; the base image no longer ships an ever-changing CLI and instead provides on-demand install helpers and a complete base toolchain.

---

## Features

### Clean, reproducible container environments

- Minimal Ubuntu 24.04 runtime with build, network, VCS and shell tooling preinstalled
- No baked-in AI CLI; install tools on demand inside the container with `install-claude`, `install-eget`, etc.
- Per-container hostname (`DESKTOP-*` / `LAPTOP-*`) and unique `machine-id`; `/.dockerenv` removed
- Consistent timezone (`TZ`, `/etc/localtime`, `/etc/timezone`) and UTF-8 locale handling
- Persistent `/workspace`; rebuild either preserves home or performs a factory reset
- `host.docker.internal` automatically resolves to the host service gateway (mapping kept in `/etc/hosts` across restarts)

### Strict network isolation and egress control

- Every host must bind an egress IP; all outbound traffic exits through the sing-box tun tunnel using that IP
- nftables default-drop rules block unexpected outbound traffic, external DNS (53/853), mDNS (5353), LLMNR (5355), NetBIOS (137/138) and link-local addresses
- `/etc/resolv.conf` is locked to `127.0.0.1` and served by the in-container sing-box DNS
- IPv6 is disabled at container startup
- Six proxy protocols: SOCKS5, VMess, VLESS, Shadowsocks, Trojan, HTTP
- Bypass whitelist for domains, CIDRs and ports with snapshots, preview, apply and rollback
- Chromium WebRTC privacy policy (mDNS hiding, disable non-proxied UDP) and SwiftShader WebGL/WebGL2 support

### Built-in environment check

The host detail page provides a read-only Environment Check with grouped results, observed values and remediation hints:

- **Container & system**: container state, timezone file consistency, locale/UTF-8
- **Browser environment**: WebRTC leak guards, WebGL/SwiftShader, visible resources vs container limits
- **Network & leaks**: sing-box process/uid, tun0 and policy routing, nft default-deny rules, DNS entry and resolution, public DNS bypass blocking, IPv6 disabled
- **Egress & transport**: exit IP matches the bound IP, exit IP geography/proxy flags (`ip-api.com`), transport encryption (TLS/REALITY)

Exit IP probing uses `ip.me`, `ifconfig.io` and `ipinfo.io/ip`; geography/timezone/proxy flags use `ip-api.com`. WebRTC/WebGL checks inspect the launch script and Chromium managed policy inside the container.

### Remote desktop and SSH development

- Admin creates a host; the user receives a one-line `curl` command or connects via SSH
- KasmVNC + Chromium desktop opens from the dashboard with one click
- SSH key management (inbound/outbound), tmux sessions, terminal and common development tools
- Configurable host path bind mounts with matching paths inside the container

### Admin dashboard

- User lifecycle: create, suspend, auto-expire, password rotation
- Host lifecycle: create, start, stop, rebuild (preserve or wipe `/workspace`), delete, resource limit editing
- Egress IP management with connectivity tests
- Bypass firewall: presets, rules, bindings, snapshots, preview → apply → rollback
- SSH keys, task list, event audit, SSE realtime updates
- New hosts default to the currently visible Docker/WSL2 CPU and memory, with an inline hint, so browser-visible resources stay consistent with container quotas

---

## Use Cases

- Isolated, controllable-egress and disposable environments for AI coding assistants (Claude Code, etc.)
- Browser, WebRTC, WebGL and timezone consistency testing
- Remote development sandboxes with dedicated egress IPs
- Multi-project / multi-user isolated development hosts
- One-click rebuildable or factory-reset demo and test hosts

> Claude Code is just one optional workload installable via `install-claude`; Purebox itself is tool-agnostic.

---

## Quick Start

No repository clone required. One command downloads the Compose file, generates `.env`, pulls the prebuilt images and starts Purebox:

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | bash
```

The installer will:

- Download `docker-compose.yml` and the environment setup script for the latest Release to `~/.purebox-server` (override with `PUREBOX_HOME=/opt/purebox`)
- Generate the admin password and JWT secret interactively (the password is shown once, save it immediately)
- Pull `ghcr.io/inherelab/purebox` images and start the services

Install a specific version:

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | PUREBOX_REF=v4.2.22 bash
```

After startup:

- Admin dashboard: `http://YOUR_HOST:8080`
- API: `http://YOUR_HOST:8080`
- SSH proxy: `YOUR_HOST:2222`

First-time setup: log into the admin dashboard → add egress IPs → create users → create hosts → share the access command.

---

## Deployment

### Requirements

- Docker Engine 28.x+
- Docker Compose v2

### Docker Compose (recommended)

Run the one-line installer above; no repository clone is needed. The generated `docker-compose.yml` and `.env` in the install directory also handle upgrades:

```bash
cd ~/.purebox-server
docker compose pull && docker compose up -d
```

### Bare-metal (requires source)

```bash
git clone https://github.com/inherelab/purebox.git
cd purebox
sudo bash deploy/scripts/deploy.sh
```

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | SQLite database path | `file:/data/cloud-cli-proxy.db` |
| `ADMIN_USERNAME` | Admin username | `admin` |
| `ADMIN_PASSWORD` | Admin password (bcrypt) | Required |
| `ADMIN_JWT_SECRET` | JWT signing secret | Required |
| `SSH_PROXY_PORT` | SSH proxy port | `2222` |
| `LOG_FORMAT` | Log format `json` / `text` | `json` |
| `LOG_LEVEL` | Log level | `info` |

---

## Architecture

```
                                                    ┌───────────────────────────────────┐
User ──curl/SSH──> Control Plane (:8080) ──Docker──> │ User Host Container               │
                        │                           │  Ubuntu 24.04 + OpenSSH           │
                       SQLite                       │  KasmVNC + Chromium               │
                        │                           │  sing-box tun tunnel              │
                  Admin UI (embed)                  │  persistent /workspace + mounts   │
                        │                           │  host.docker.internal → host      │
                  SSH Proxy (:2222)                 │         ↓                         │
                                                    │  Dedicated Egress IP              │
                                                    └───────────────────────────────────┘
```

| Component | Description |
|-----------|-------------|
| **Control Plane** | Go API — auth, user/host management, egress/Bypass orchestration, environment checks, SSH proxy |
| **Host Agent** | Privileged executor for Docker containers, network namespaces, nftables and tunnels (embedded by default) |
| **User Host Container** | Ubuntu 24.04 with OpenSSH, base toolchain, KasmVNC, Chromium and sing-box |
| **SQLite** | Persists users, hosts, egress IPs, tasks, events and audit logs (WAL mode) |
| **Admin SPA** | React 19 + TypeScript + Vite + Tailwind CSS |

---

## Local Development

```bash
make setup    # Install dependencies
make dev      # Backend + frontend hot reload (API :8080, frontend localhost:2568)
make test     # Run tests
```

See `make help` for all commands.

---

## Contributing

Bug reports and feature requests: open an [Issue](https://github.com/inherelab/purebox/issues).

Pull request process:

1. Fork the repo, create a feature branch from `main`
2. Make your changes and ensure `make test` passes
3. Commit per feature and describe what and why in the PR

---

## Documentation

Full docs on [GitHub Pages](https://inherelab.github.io/purebox/en/): quick start, deployment, configuration, architecture, API reference, troubleshooting.

---

## License

[MIT](LICENSE)
