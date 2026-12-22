#!/bin/sh
set -eu

REPO="${SOPHIA_REPO:-DI3G0Amador/sophiacode-go}"
INSTALL_DIR="${SOPHIA_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${SOPHIA_VERSION:-}"

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Error: required command '$1' not found." >&2
    exit 1
  fi
}

need_cmd curl
need_cmd tar
need_cmd uname

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  linux) OS="linux" ;;
  darwin) OS="darwin" ;;
  *)
    echo "Error: unsupported OS '$OS'. Download a release archive from https://github.com/${REPO}/releases" >&2
    exit 1
    ;;
esac

RAW_ARCH="$(uname -m)"
case "$RAW_ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *)
    echo "Error: unsupported architecture '$RAW_ARCH'." >&2
    exit 1
    ;;
esac

if [ -z "$VERSION" ]; then
  API_URL="https://api.github.com/repos/${REPO}/releases/latest"
  VERSION="$(curl -fsSL "$API_URL" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  if [ -z "$VERSION" ]; then
    echo "Error: could not resolve latest release tag from ${API_URL}." >&2
    exit 1
  fi
fi

TAG="$VERSION"
case "$TAG" in
  v*) VER="${TAG#v}" ;;
  *)
    VER="$TAG"
    TAG="v${TAG}"
    ;;
esac

ARCHIVE="sophiacode_${VER}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

echo "Downloading SophiaCode ${TAG} (${OS}/${ARCH})..."
curl -fsSL "${BASE_URL}/${ARCHIVE}" -o "${TMP_DIR}/${ARCHIVE}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

EXPECTED="$(grep "  ${ARCHIVE}\$" "${TMP_DIR}/checksums.txt" | awk '{print $1}' | head -n 1)"
if [ -z "$EXPECTED" ]; then
  EXPECTED="$(grep " ${ARCHIVE}\$" "${TMP_DIR}/checksums.txt" | awk '{print $1}' | head -n 1)"
fi
if [ -z "$EXPECTED" ]; then
  echo "Error: checksum entry for '${ARCHIVE}' not found in checksums.txt." >&2
  exit 1
fi

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "${TMP_DIR}/${ARCHIVE}" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL="$(shasum -a 256 "${TMP_DIR}/${ARCHIVE}" | awk '{print $1}')"
else
  echo "Error: neither 'sha256sum' nor 'shasum' is available to verify checksum." >&2
  exit 1
fi

if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "Error: SHA-256 verification failed for ${ARCHIVE}." >&2
  echo "  expected: ${EXPECTED}" >&2
  echo "  actual:   ${ACTUAL}" >&2
  exit 1
fi

tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "$TMP_DIR" sophiacode
mkdir -p "$INSTALL_DIR"
install -m 0755 "${TMP_DIR}/sophiacode" "${INSTALL_DIR}/sophiacode"

echo "Installed SophiaCode ${TAG} to ${INSTALL_DIR}/sophiacode"
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    echo ""
    echo "Add ${INSTALL_DIR} to your PATH:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac
