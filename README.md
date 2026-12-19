<div align="center">

<img src="docs/public/logo.svg" width="88" height="88" alt="Purebox" />

# Purebox

**可复现、强隔离的纯净容器主机平台。一条命令创建带独立出口 IP、SSH 和远程桌面的开发环境。**

[![CI](https://github.com/inherelab/purebox/actions/workflows/ci.yml/badge.svg)](https://github.com/inherelab/purebox/actions/workflows/ci.yml)
[![Images](https://github.com/inherelab/purebox/actions/workflows/build-images.yml/badge.svg)](https://github.com/inherelab/purebox/actions/workflows/build-images.yml)
[![Release](https://img.shields.io/github/v/release/inherelab/purebox)](https://github.com/inherelab/purebox/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.en.md) | [文档](https://inherelab.github.io/purebox/)

</div>

---

## Purebox 是什么？

Purebox 是一个自托管的容器主机平台。它把一台环境干净、网络隔离、可随时重建的开发机装进 Docker 容器里，通过浏览器后台统一创建和管理。

每个主机容器都有：

- 独立绑定的出口 IP，HTTP / DNS / WebRTC 等所有流量统一走 sing-box 隧道
- nftables 默认拒绝直连 + 本地 DNS 锁定 + IPv6 禁用
- 独立的 `/workspace` 持久化目录和可配置的宿主机挂载
- SSH 接入、Web 远程桌面（KasmVNC + Chromium）
- 一套只读的环境检查，直接告诉你主机环境是否干净正常

Purebox 面向的是**干净、隔离、可复现的环境本身**，不是某一个工具的包装器。Claude Code 或其他 AI 编程 CLI 只是可以在这样的环境里按需安装的一种使用场景；基础镜像不再预装容易过期的 CLI，而是提供按需安装命令和完整的基础开发工具链。

---

## 核心特性

### 干净、可复现的容器环境

- 基于 Ubuntu 24.04 的精简运行时镜像，基础开发工具（编译、网络、版本控制、脚本工具）预装齐全
- 不预装易过期的 AI CLI；需要时在容器内执行 `install-claude`、`install-eget` 等按需安装命令
- 每个容器有独立主机名（`DESKTOP-*` / `LAPTOP-*`）和独立 `machine-id`，并移除 `/.dockerenv` 等容器标记
- 统一处理时区（`TZ`、`/etc/localtime`、`/etc/timezone`）和 UTF-8 语言环境，避免系统时间与浏览器时间不一致
- `/workspace` 数据持久化；重建支持“保留主目录并重置系统层”或“工厂重置”
- 容器内可直接访问 `host.docker.internal` 访问宿主机上的服务（自动维护 `/etc/hosts` 映射，无需手动查 IP）

### 严格的网络隔离与出口控制

- 每个主机必须绑定一个出口 IP，所有出网流量通过 sing-box tun 隧道从指定出口发出
- nftables 默认丢弃非预期出站流量，显式阻断外部 DNS（53/853）、mDNS（5353）、LLMNR（5355）、NetBIOS（137/138）和 link-local 地址
- `/etc/resolv.conf` 锁定到 `127.0.0.1`，由容器内 sing-box DNS 处理解析
- IPv6 在容器启动时禁用
- 支持 SOCKS5、VMess、VLESS、Shadowsocks、Trojan、HTTP 六种代理协议
- 支持 Bypass 白名单：按域名、CIDR、端口放行部分流量走宿主机直连，支持快照、预览、应用和回滚
- 内置 Chromium WebRTC 隐私策略（mDNS 隐藏、禁用非代理 UDP）和 SwiftShader WebGL/WebGL2 支持

### 内置环境检查

主机详情页提供只读「环境检查」，点击后返回分组结果、实测值和修复建议，用于确认主机环境是否干净正常。检查涵盖：

- **容器与系统**：容器状态、时区文件一致性、语言/UTF-8
- **浏览器环境**：WebRTC 防泄漏配置、WebGL/SwiftShader、可见资源与容器配额一致性
- **网络与防泄漏**：sing-box 进程与降权运行、tun0/策略路由、nft 默认拒绝规则、DNS 解析入口与可用性、公网 DNS 旁路阻断、IPv6 禁用
- **出口与传输**：出口 IP 与绑定是否一致、出口 IP 地区/代理标记（`ip-api.com`）、传输加密（TLS/REALITY）
  
出口 IP 多源探测使用 `ip.me`、`ifconfig.io`、`ipinfo.io/ip`，地区/时区/代理标记使用 `ip-api.com`；WebRTC/WebGL 项检查容器内启动脚本和 Chromium 托管策略，不依赖浏览器界面。

### 远程桌面与 SSH 开发

- 管理员在后台创建主机后，用户拿到一条 `curl` 接入命令，也可以直接 SSH 登录
- 容器内置 KasmVNC + Chromium，一键打开远程桌面
- 支持 SSH 密钥管理（入站/出站）、tmux 多端会话、终端和常用开发工具
- 支持在后台配置宿主机目录挂载（bind mount），路径与宿主机保持一致

### 管理后台

- 用户生命周期：创建、停用、过期自动停机、密码轮换
- 主机生命周期：创建、启动、停止、重建（保留/清空 `/workspace`）、删除、资源限制修改
- 出口 IP 管理：增删改查、连通性测试
- Bypass 防火墙：预设、规则、绑定、快照版本、预览 → 应用 → 回滚
- SSH 密钥管理、审计事件、任务列表、SSE 实时推送
- 创建主机时默认按当前 Docker/WSL2 可见资源填入 CPU/内存，并显示可见资源提示，避免浏览器指纹与容器配额不一致

---

## 适用场景

- 为 AI 编程助手（Claude Code 等）提供隔离、可控出口和可随时重置的运行环境
- 浏览器、WebRTC、WebGL、时区等环境一致性测试
- 需要独立出口 IP 的远程开发沙箱
- 多项目/多用户的临时或长期隔离开发环境
- 需要一键重建、工厂重置的演示或测试主机

> Claude Code 只是可以通过 `install-claude` 按需安装的场景之一，Purebox 本身不绑定任何特定 AI 工具。

---

## 快速开始

无需克隆仓库，一行命令下载 Compose 配置、生成 `.env`、拉取预构建镜像并启动：

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | bash
```

安装脚本会：

- 下载最新 Release 的 `docker-compose.yml` 和初始化脚本到 `~/.purebox-server`（可用 `PUREBOX_HOME=/opt/purebox` 修改）
- 交互式生成管理员密码和 JWT 密钥（密码只显示一次，请立即保存）
- 拉取 `ghcr.io/inherelab/purebox` 镜像并启动服务

指定版本：

```bash
curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | PUREBOX_REF=v4.2.22 bash
```

启动后：

- 管理后台：`http://YOUR_HOST:8080`
- API：`http://YOUR_HOST:8080`
- SSH 代理：`YOUR_HOST:2222`

首次使用：登录管理后台 → 添加出口 IP → 创建用户 → 创建主机 → 把接入命令发给用户。

---

## 安装

### 环境要求

- Docker Engine 28.x+
- Docker Compose v2

### Docker Compose（推荐）

直接运行上方的一键安装脚本即可，无需克隆仓库。安装目录中的 `docker-compose.yml` 和 `.env` 可继续用于升级：

```bash
cd ~/.purebox-server
docker compose pull && docker compose up -d
```

### 宿主机直接部署（需源码）

```bash
git clone https://github.com/inherelab/purebox.git
cd purebox
sudo bash deploy/scripts/deploy.sh
```

### 环境变量

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `DATABASE_URL` | SQLite 数据库路径 | `file:/data/cloud-cli-proxy.db` |
| `ADMIN_USERNAME` | 管理员用户名 | `admin` |
| `ADMIN_PASSWORD` | 管理员密码（bcrypt） | 必填 |
| `ADMIN_JWT_SECRET` | JWT 签名密钥 | 必填 |
| `SSH_PROXY_PORT` | SSH 代理端口 | `2222` |
| `LOG_FORMAT` | 日志格式 `json` / `text` | `json` |
| `LOG_LEVEL` | 日志级别 | `info` |

---

## 架构

```
                                                    ┌───────────────────────────────────┐
用户 ──curl/SSH──> Control Plane (:8080) ──Docker──>  │ 用户主机容器                       │
                        │                            │  Ubuntu 24.04 + OpenSSH            │
                       SQLite                        │  KasmVNC + Chromium                │
                        │                            │  sing-box tun 隧道                 │
                  Admin UI (embed)                   │  /workspace 持久化 + 可选挂载       │
                        │                            │  host.docker.internal → 宿主机      │
                  SSH Proxy (:2222)                  │         ↓                         │
                                                     │  指定出口 IP                       │
                                                     └───────────────────────────────────┘
```

| 组件 | 说明 |
|------|------|
| **Control Plane** | Go API，认证、用户/主机管理、出口 IP 与 Bypass 编排、环境检查、SSH 代理 |
| **Host Agent** | 特权执行层，管理 Docker 容器、网络命名空间、nftables 和隧道（默认内嵌运行） |
| **用户主机容器** | Ubuntu 24.04，预装 OpenSSH、基础工具链、KasmVNC、Chromium、sing-box |
| **SQLite** | 持久化用户、主机、出口 IP、任务、事件、审计日志（WAL 模式） |
| **Admin SPA** | React 19 + TypeScript + Vite + Tailwind CSS |

---

## 本地开发

```bash
make setup    # 安装依赖
make dev      # 后端 + 前端热重载（API :8080，前端 localhost:2568）
make test     # 运行测试
```

更多命令见 `make help`。

---

## 贡献

Bug 报告和功能建议请提交 [Issue](https://github.com/inherelab/purebox/issues)。

Pull Request 流程：

1. Fork 仓库，从 `main` 分支创建 feature 分支
2. 修改代码，确保 `make test` 通过
3. 按功能点提交，提交 PR 描述改了什么、为什么改

---

## 文档

完整文档见 [GitHub Pages](https://inherelab.github.io/purebox/)：快速开始、部署指南、配置参考、架构说明、API 参考、故障排查。

---

## 许可证

[MIT](LICENSE)
