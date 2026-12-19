#!/usr/bin/env bash
set -euo pipefail

# Purebox 服务端安装脚本（无需克隆仓库）
# 用法:
#   curl -fsSL https://raw.githubusercontent.com/inherelab/purebox/main/deploy/scripts/install.sh | bash
# 可选环境变量:
#   PUREBOX_HOME=/opt/purebox  安装目录（默认 ~/.purebox-server）
#   PUREBOX_REF=v4.2.22        安装的版本 tag（默认最新 Release，回退 main）
#   PUREBOX_REPO=inherelab/purebox

REPO="${PUREBOX_REPO:-inherelab/purebox}"
INSTALL_DIR="${PUREBOX_HOME:-$HOME/.purebox-server}"

log()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m警告:\033[0m %s\n' "$*"; }
err()  { printf '\033[1;31m错误:\033[0m %s\n' "$*" >&2; exit 1; }

need() {
  command -v "$1" >/dev/null 2>&1 || err "缺少必需命令: $1"
}

need curl
need docker
docker compose version >/dev/null 2>&1 || err "需要 Docker Compose v2（docker compose）"
docker info >/dev/null 2>&1 || err "无法连接 Docker daemon，请确认 Docker 已启动且当前用户有权限"

REF="${PUREBOX_REF:-}"
if [[ -z "$REF" ]]; then
  REF="$(curl -fsSL --max-time 10 "https://api.github.com/repos/${REPO}/releases/latest" 2>/dev/null \
    | sed -n 's/^[[:space:]]*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' \
    | head -n 1 || true)"
  if [[ -z "$REF" ]]; then
    warn "无法获取最新 Release，使用 main 分支"
    REF="main"
  fi
fi

RAW_BASE="https://raw.githubusercontent.com/${REPO}/${REF}"
log "安装版本: ${REF}"
log "安装目录: ${INSTALL_DIR}"

mkdir -p "${INSTALL_DIR}/deploy/scripts"

download() {
  local url="$1" dest="$2" tmp
  tmp="${dest}.tmp.$$"
  curl -fsSL --retry 3 --retry-delay 2 "${url}" -o "${tmp}" \
    || { rm -f "${tmp}"; err "下载失败: ${url}"; }
  mv -f "${tmp}" "${dest}"
}

if [[ -f "${INSTALL_DIR}/docker-compose.yml" ]]; then
  backup="${INSTALL_DIR}/docker-compose.yml.bak.$(date +%s)"
  cp "${INSTALL_DIR}/docker-compose.yml" "${backup}"
  log "已备份原有 compose 文件: ${backup}"
fi

log "下载 Docker Compose 配置..."
download "${RAW_BASE}/docker-compose.yml" "${INSTALL_DIR}/docker-compose.yml"

log "下载环境初始化脚本..."
download "${RAW_BASE}/deploy/scripts/setup-env.sh" "${INSTALL_DIR}/deploy/scripts/setup-env.sh"
chmod +x "${INSTALL_DIR}/deploy/scripts/setup-env.sh"

cd "${INSTALL_DIR}"

if [[ ! -f .env ]]; then
  log "生成 .env（需要输入管理员用户名，并确认镜像源）..."
  if [[ -r /dev/tty && -w /dev/tty ]]; then
    bash deploy/scripts/setup-env.sh </dev/tty
  else
    printf '\n\n' | bash deploy/scripts/setup-env.sh
  fi
else
  log ".env 已存在，保留现有配置"
fi

log "拉取镜像..."
docker compose pull

log "启动服务..."
docker compose up -d

log "等待健康检查..."
healthy=0
for _ in $(seq 1 30); do
  if curl -sf --max-time 2 http://127.0.0.1:8080/healthz >/dev/null 2>&1; then
    healthy=1
    break
  fi
  sleep 1
done

if [[ "${healthy}" -ne 1 ]]; then
  warn "服务尚未在 30 秒内就绪，请检查: cd ${INSTALL_DIR} && docker compose logs control-plane"
else
  log "服务已就绪: http://127.0.0.1:8080/healthz"
fi

echo ""
log "Purebox 已启动"
echo "  管理后台 / API: http://YOUR_HOST:8080"
echo "  SSH 代理:       YOUR_HOST:2222"
echo "  安装目录:       ${INSTALL_DIR}"
echo ""
log "升级: cd ${INSTALL_DIR} && docker compose pull && docker compose up -d"
