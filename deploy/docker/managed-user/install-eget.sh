#!/usr/bin/env bash
# Install eget (https://github.com/inherelab/eget) into ~/.local/bin.
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: install-eget [version]

Install eget into ${INSTALL_DIR:-$HOME/.local/bin}/eget.
  version   optional release tag/version, default: latest (e.g. 1.18.0 or v1.18.0)

Environment:
  INSTALL_DIR   target directory (default: $HOME/.local/bin)
EOF
}

case "${1:-}" in
  -h|--help)
    usage
    exit 0
    ;;
esac

VERSION="${1:-latest}"
case "$(uname -s)" in
  Linux) OS=linux ;;
  Darwin) OS=darwin ;;
  *)
    echo "install-eget: unsupported OS: $(uname -s)" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *)
    echo "install-eget: unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

if [ "$VERSION" = "latest" ]; then
  URL_BASE="https://github.com/inherelab/eget/releases/latest/download"
else
  case "$VERSION" in
    v*) TAG="$VERSION" ;;
    *) TAG="v${VERSION}" ;;
  esac
  URL_BASE="https://github.com/inherelab/eget/releases/download/${TAG}"
fi
ASSET="eget-${OS}-${ARCH}.tar.gz"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "Downloading eget (${OS}-${ARCH})..."
curl -fsSL "${URL_BASE}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
tar -xzf "${TMP_DIR}/${ASSET}" -C "${TMP_DIR}"
BIN="$(find "${TMP_DIR}" -maxdepth 2 -type f -name 'eget*' ! -name '*.tar.gz' | head -n 1)"
if [ -z "$BIN" ]; then
  echo "install-eget: eget binary not found in ${ASSET}" >&2
  exit 1
fi

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "${INSTALL_DIR}"
install -m 0755 "${BIN}" "${INSTALL_DIR}/eget"
echo "Installed ${INSTALL_DIR}/eget"
"${INSTALL_DIR}/eget" --version
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) echo "NOTE: ${INSTALL_DIR} is not in PATH. Run: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac
