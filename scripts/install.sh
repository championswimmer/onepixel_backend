#!/usr/bin/env bash
set -euo pipefail

VERSION="${ONEPIXEL_VERSION:-latest}"
INSTALL_DIR="${ONEPIXEL_INSTALL_DIR:-${HOME}/.local/bin}"
CREATE_ALIAS="${ONEPIXEL_CREATE_ALIAS:-}"
REPO="${ONEPIXEL_REPO:-championswimmer/onepixel_backend}"
DOWNLOAD_BASE_URL="${ONEPIXEL_DOWNLOAD_BASE_URL:-}"

usage() {
  cat <<'EOF'
Install the Onepixel CLI (`onepixel`).

Usage:
  install.sh [options]

Options:
  --version <tag>     Release tag to install (default: latest; env: ONEPIXEL_VERSION)
  --dir <path>        Installation directory (default: ~/.local/bin; env: ONEPIXEL_INSTALL_DIR)
  --with-1px          Create '1px' shortcut symlink without prompting
  --no-1px            Skip creating '1px' shortcut symlink without prompting
  --repo <owner/name> GitHub repository (default: championswimmer/onepixel_backend; env: ONEPIXEL_REPO)
  -h, --help          Show this help message

Environment variables:
  ONEPIXEL_VERSION           Release version tag (default: latest)
  ONEPIXEL_INSTALL_DIR       Target bin directory (default: ~/.local/bin)
  ONEPIXEL_CREATE_ALIAS      'yes' or 'no' to skip interactive '1px' prompt
  ONEPIXEL_REPO              GitHub repo slug (default: championswimmer/onepixel_backend)
  ONEPIXEL_DOWNLOAD_BASE_URL Override base URL for release artifacts and checksums
EOF
}

require_arg() {
  local flag="$1"
  local val="${2:-}"
  if [[ -z "${val}" ]]; then
    echo "Error: ${flag} requires a non-empty value." >&2
    exit 1
  fi
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      require_arg "$1" "${2:-}"
      VERSION="$2"
      shift 2
      ;;
    --version=*)
      VERSION="${1#*=}"
      require_arg "--version" "${VERSION}"
      shift
      ;;
    --dir)
      require_arg "$1" "${2:-}"
      INSTALL_DIR="$2"
      shift 2
      ;;
    --dir=*)
      INSTALL_DIR="${1#*=}"
      require_arg "--dir" "${INSTALL_DIR}"
      shift
      ;;
    --with-1px)
      CREATE_ALIAS="yes"
      shift
      ;;
    --no-1px)
      CREATE_ALIAS="no"
      shift
      ;;
    --repo)
      require_arg "$1" "${2:-}"
      REPO="$2"
      shift 2
      ;;
    --repo=*)
      REPO="${1#*=}"
      require_arg "--repo" "${REPO}"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Error: unknown option '$1'. Use --help for usage." >&2
      exit 1
      ;;
  esac
done

while [[ "${INSTALL_DIR}" != "/" && "${INSTALL_DIR}" == */ ]]; do
  INSTALL_DIR="${INSTALL_DIR%/}"
done

if [[ -n "${CREATE_ALIAS}" ]]; then
  alias_lc="$(printf '%s' "${CREATE_ALIAS}" | tr '[:upper:]' '[:lower:]')"
  case "${alias_lc}" in
    yes|y|true|1) CREATE_ALIAS="yes" ;;
    no|n|false|0) CREATE_ALIAS="no" ;;
    *)
      echo "Error: invalid ONEPIXEL_CREATE_ALIAS='${CREATE_ALIAS}' (expected 'yes' or 'no')." >&2
      exit 1
      ;;
  esac
fi

detect_os() {
  local raw_os
  raw_os="$(uname -s)"
  case "${raw_os}" in
    Linux)  echo "linux" ;;
    Darwin) echo "darwin" ;;
    *)
      echo "Error: unsupported operating system '${raw_os}'." >&2
      exit 1
      ;;
  esac
}

detect_arch() {
  local raw_arch
  raw_arch="$(uname -m)"
  case "${raw_arch}" in
    x86_64|amd64)     echo "amd64" ;;
    aarch64|arm64)    echo "arm64" ;;
    i386|i686)        echo "386" ;;
    armv7*)           echo "armv7" ;;
    *)
      echo "Error: unsupported architecture '${raw_arch}'." >&2
      exit 1
      ;;
  esac
}

for cmd in curl tar; do
  if ! command -v "${cmd}" >/dev/null 2>&1; then
    echo "Error: required tool '${cmd}' is not installed." >&2
    exit 1
  fi
done

SHA_CMD=""
if command -v sha256sum >/dev/null 2>&1; then
  SHA_CMD="sha256sum"
elif command -v shasum >/dev/null 2>&1; then
  SHA_CMD="shasum"
else
  echo "Error: neither 'sha256sum' nor 'shasum' is installed." >&2
  exit 1
fi

OS="$(detect_os)"
ARCH="$(detect_arch)"
ASSET="onepixel-cli-${OS}-${ARCH}.tar.gz"
CHECKSUMS_FILE="onepixel-cli-checksums.txt"

if [[ -n "${DOWNLOAD_BASE_URL}" ]]; then
  BASE_URL="${DOWNLOAD_BASE_URL%/}"
elif [[ -z "${VERSION}" || "${VERSION}" == "latest" ]]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

echo "Downloading ${ASSET} from ${BASE_URL}..."
curl -fsSL "${BASE_URL}/${ASSET}" -o "${TMP_DIR}/${ASSET}"
curl -fsSL "${BASE_URL}/${CHECKSUMS_FILE}" -o "${TMP_DIR}/${CHECKSUMS_FILE}"

EXPECTED_HASH="$(
  awk -v asset="${ASSET}" '
    {
      file = $2
      sub(/\r$/, "", file)
      sub(/^\*/, "", file)
      if (file == asset) {
        print tolower($1)
        exit
      }
    }
  ' "${TMP_DIR}/${CHECKSUMS_FILE}"
)"

if [[ -z "${EXPECTED_HASH}" ]]; then
  echo "Error: checksum entry for '${ASSET}' not found in ${CHECKSUMS_FILE}." >&2
  exit 1
fi

if [[ "${SHA_CMD}" == "sha256sum" ]]; then
  ACTUAL_HASH="$(sha256sum "${TMP_DIR}/${ASSET}" | awk '{print tolower($1)}')"
else
  ACTUAL_HASH="$(shasum -a 256 "${TMP_DIR}/${ASSET}" | awk '{print tolower($1)}')"
fi

if [[ "${ACTUAL_HASH}" != "${EXPECTED_HASH}" ]]; then
  echo "Error: SHA256 checksum verification failed for ${ASSET}." >&2
  echo "  Expected: ${EXPECTED_HASH}" >&2
  echo "  Actual:   ${ACTUAL_HASH}" >&2
  exit 1
fi

echo "Checksum verified (${ACTUAL_HASH})."

tar -xzf "${TMP_DIR}/${ASSET}" -C "${TMP_DIR}"
if [[ ! -f "${TMP_DIR}/onepixel" ]]; then
  echo "Error: extracted archive did not contain 'onepixel' binary." >&2
  exit 1
fi
chmod 755 "${TMP_DIR}/onepixel"

USE_SUDO=0
if mkdir -p "${INSTALL_DIR}" 2>/dev/null && [[ -w "${INSTALL_DIR}" ]]; then
  USE_SUDO=0
elif command -v sudo >/dev/null 2>&1; then
  USE_SUDO=1
  sudo mkdir -p "${INSTALL_DIR}"
else
  echo "Error: cannot create or write to '${INSTALL_DIR}' and 'sudo' is not available." >&2
  exit 1
fi

run_privileged() {
  if [[ "${USE_SUDO}" -eq 1 ]]; then
    sudo "$@"
  else
    "$@"
  fi
}

run_privileged install -m 755 "${TMP_DIR}/onepixel" "${INSTALL_DIR}/onepixel"
echo "Installed onepixel to ${INSTALL_DIR}/onepixel"

if [[ -z "${CREATE_ALIAS}" ]]; then
  if (: </dev/tty) 2>/dev/null; then
    printf "Create '1px' shortcut symlink to 'onepixel'? [Y/n] " >&2
    read -r reply </dev/tty || reply=""
    reply_lc="$(printf '%s' "${reply}" | tr '[:upper:]' '[:lower:]')"
    case "${reply_lc}" in
      ""|y|yes) CREATE_ALIAS="yes" ;;
      n|no)     CREATE_ALIAS="no" ;;
      *)
        echo "Unrecognized response '${reply}', skipping '1px' symlink." >&2
        CREATE_ALIAS="no"
        ;;
    esac
  else
    CREATE_ALIAS="yes"
    echo "No interactive TTY detected; creating '1px' shortcut symlink (set ONEPIXEL_CREATE_ALIAS=no to skip)." >&2
  fi
fi

if [[ "${CREATE_ALIAS}" == "yes" ]]; then
  run_privileged ln -sf "${INSTALL_DIR}/onepixel" "${INSTALL_DIR}/1px"
  echo "Created shortcut symlink ${INSTALL_DIR}/1px -> ${INSTALL_DIR}/onepixel"
fi

case ":${PATH}:" in
  *":${INSTALL_DIR}:"*)
    ;;
  *)
    shell_rc="~/.bashrc"
    case "${SHELL:-}" in
      */zsh)  shell_rc="~/.zshrc" ;;
      */bash) shell_rc="~/.bashrc" ;;
    esac
    echo ""
    echo "Note: '${INSTALL_DIR}' is not in your PATH."
    echo "Add it by appending the following line to ${shell_rc}:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac

echo ""
echo "Installed version:"
"${INSTALL_DIR}/onepixel" version || true

echo ""
echo "Next steps:"
echo "  onepixel login"
if [[ "${CREATE_ALIAS}" == "yes" ]]; then
  echo "  1px login"
fi
