#!/usr/bin/env bash
set -euo pipefail

# Resolve repository root regardless of caller working directory.
cd "$(dirname "${BASH_SOURCE[0]}")/.."

VERSION="${VERSION:-dev}"
COMMIT="${COMMIT:-$(git rev-parse --short HEAD 2>/dev/null || echo none)}"
DATE="${DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
OUT_DIR="${OUT_DIR:-dist/cli}"

rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"
OUT_DIR_ABS="$(cd "${OUT_DIR}" && pwd)"

WORK_DIR="$(mktemp -d)"
cleanup() {
  rm -rf "${WORK_DIR}"
}
trap cleanup EXIT

LDFLAGS="-s -w -X onepixel_backend/cli/internal/version.Version=${VERSION} -X onepixel_backend/cli/internal/version.Commit=${COMMIT} -X onepixel_backend/cli/internal/version.Date=${DATE}"

build_target() {
  local goos="$1"
  local goarch="$2"
  local goarm="$3"
  local archive_label="$4"

  local bin_name="onepixel"
  local ext="tar.gz"
  if [[ "${goos}" == "windows" ]]; then
    bin_name="onepixel.exe"
    ext="zip"
  fi

  local archive_name="onepixel-cli-${archive_label}.${ext}"
  local stage_dir
  stage_dir="$(mktemp -d "${WORK_DIR}/stage.XXXXXX")"

  echo "Building ${archive_name} (${goos}/${goarch}${goarm:+ v${goarm}})..."

  if [[ -n "${goarm}" ]]; then
    CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" GOARM="${goarm}" \
      go build -trimpath -ldflags "${LDFLAGS}" -o "${stage_dir}/${bin_name}" ./cli
  else
    CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" \
      go build -trimpath -ldflags "${LDFLAGS}" -o "${stage_dir}/${bin_name}" ./cli
  fi

  if [[ "${ext}" == "tar.gz" ]]; then
    (
      cd "${stage_dir}"
      tar -czf "${OUT_DIR_ABS}/${archive_name}" "${bin_name}"
    )
  else
    if command -v zip >/dev/null 2>&1; then
      (
        cd "${stage_dir}"
        zip -q "${OUT_DIR_ABS}/${archive_name}" "${bin_name}"
      )
    elif command -v python3 >/dev/null 2>&1; then
      (
        cd "${stage_dir}"
        python3 -m zipfile -c "${OUT_DIR_ABS}/${archive_name}" "${bin_name}"
      )
    else
      echo "Error: neither 'zip' nor 'python3' is available to create ${archive_name}" >&2
      exit 1
    fi
  fi

  rm -rf "${stage_dir}"
}

build_target "linux"   "amd64" ""  "linux-amd64"
build_target "linux"   "arm64" ""  "linux-arm64"
build_target "linux"   "386"   ""  "linux-386"
build_target "linux"   "arm"   "7" "linux-armv7"
build_target "darwin"  "amd64" ""  "darwin-amd64"
build_target "darwin"  "arm64" ""  "darwin-arm64"
build_target "windows" "amd64" ""  "windows-amd64"
build_target "windows" "arm64" ""  "windows-arm64"
build_target "windows" "386"   ""  "windows-386"

echo "Generating checksums..."
(
  cd "${OUT_DIR_ABS}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum *.tar.gz *.zip > onepixel-cli-checksums.txt
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 *.tar.gz *.zip > onepixel-cli-checksums.txt
  else
    echo "Error: neither 'sha256sum' nor 'shasum' is available" >&2
    exit 1
  fi
)

echo "Release artifacts written to ${OUT_DIR}:"
ls -lh "${OUT_DIR}"
