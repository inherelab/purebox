#!/usr/bin/env bash
# Install the latest (or a specified) Claude Code CLI into ~/.local/bin.
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: install-claude [version]

Install Claude Code CLI into ${INSTALL_DIR:-$HOME/.local/bin}/claude.
  version   optional release version, default: latest (e.g. 2.1.352)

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
BASE_URL="https://downloads.claude.ai/claude-code-releases"

case "$(uname -s)" in
  Linux) OS=linux ;;
  Darwin) OS=darwin ;;
  *)
    echo "install-claude: unsupported OS: $(uname -s)" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH=x64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *)
    echo "install-claude: unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

LIBC=""
if [ "$OS" = "linux" ] && command -v ldd >/dev/null 2>&1 && ldd --version 2>&1 | grep -qi musl; then
  LIBC="-musl"
fi
PLATFORM="${OS}-${ARCH}${LIBC}"

if [ "$VERSION" = "latest" ]; then
  VERSION="$(curl -fsSL "${BASE_URL}/latest" | tr -d '[:space:]')"
fi
VERSION="${VERSION#v}"
if [ -z "$VERSION" ]; then
  echo "install-claude: failed to determine Claude Code version" >&2
  exit 1
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

curl -fsSL "${BASE_URL}/${VERSION}/manifest.json" -o "${TMP_DIR}/manifest.json"
CHECKSUM="$(jq -r --arg p "$PLATFORM" '.platforms[$p].checksum // empty' "${TMP_DIR}/manifest.json")"
if [ -z "$CHECKSUM" ]; then
  echo "install-claude: unsupported platform '${PLATFORM}' in manifest for ${VERSION}" >&2
  echo "install-claude: available platforms: $(jq -r '.platforms | keys | join(", ")' "${TMP_DIR}/manifest.json")" >&2
  exit 1
fi

echo "Downloading Claude Code ${VERSION} (${PLATFORM})..."
curl -fsSL "${BASE_URL}/${VERSION}/${PLATFORM}/claude" -o "${TMP_DIR}/claude"

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP_DIR}/claude" | awk '{print $1}')"
else
  ACTUAL="$(shasum -a 256 "${TMP_DIR}/claude" | awk '{print $1}')"
fi
if [ "$ACTUAL" != "$CHECKSUM" ]; then
  echo "install-claude: checksum mismatch for ${VERSION} (${PLATFORM})" >&2
  echo "  expected: ${CHECKSUM}" >&2
  echo "  actual:   ${ACTUAL}" >&2
  exit 1
fi

INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "${INSTALL_DIR}"
install -m 0755 "${TMP_DIR}/claude" "${INSTALL_DIR}/claude"
echo "Installed ${INSTALL_DIR}/claude"
"${INSTALL_DIR}/claude" --version
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *) echo "NOTE: ${INSTALL_DIR} is not in PATH. Run: export PATH=\"${INSTALL_DIR}:\$PATH\"" ;;
esac
