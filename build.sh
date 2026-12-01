#!/usr/bin/env bash
# Build script for Unbind.
#
# The Go toolchain is the build system; this script is just a convenience
# wrapper around the commands documented in Todo.md.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

MODULE="github.com/ngbcoder/Unbind"
CMD="./cmd/unbind"
BIN_DIR="${BIN_DIR:-bin}"

# The default release target is linux/amd64 with cgo disabled. Override these
# with GOOS_TARGET=windows GOARCH_TARGET=amd64 etc. for other platforms.
GOOS_TARGET="${GOOS_TARGET:-linux}"
GOARCH_TARGET="${GOARCH_TARGET:-amd64}"
CGO="${CGO_ENABLED:-0}"

log() { printf '==> %s\n' "$*"; }

binary_name() {
  if [ "$GOOS_TARGET" = "windows" ]; then
    printf '%s/unbind.exe' "$BIN_DIR"
  else
    printf '%s/unbind' "$BIN_DIR"
  fi
}

# Version metadata for the release build. Missing git metadata is not fatal.
ldflags() {
  local version commit build_date
  version="$(git describe --tags --always --dirty 2>/dev/null || printf 'dev')"
  commit="$(git rev-parse --short HEAD 2>/dev/null || printf 'unknown')"
  build_date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf -- '-s -w -X %s/internal/version.Version=%s -X %s/internal/version.Commit=%s -X %s/internal/version.BuildDate=%s' \
    "$MODULE" "$version" "$MODULE" "$commit" "$MODULE" "$build_date"
}

do_build() {
  local output="$1"
  shift
  mkdir -p "$BIN_DIR"
  log "building $output (GOOS=$GOOS_TARGET GOARCH=$GOARCH_TARGET CGO_ENABLED=$CGO)"
  CGO_ENABLED="$CGO" GOOS="$GOOS_TARGET" GOARCH="$GOARCH_TARGET" \
    go build -trimpath "$@" -o "$output" "$CMD"
}

usage() {
  cat <<'EOF'
Usage: ./build.sh [target]

Targets:
  build       Build the binary into bin/ (default target)
  release     Optimized, version-stamped build into bin/
  check       Run go vet and the test suite
  test        go test ./...
  test-race   go test -race ./... (requires cgo and a C compiler)
  vet         go vet ./...
  fmt         Format all Go files (gofmt -w)
  fmt-check   Fail if any Go file is not formatted
  clean       Remove the built binary
  help        Show this help

Environment:
  GOOS_TARGET     Target OS (default: linux)
  GOARCH_TARGET   Target architecture (default: amd64)
  CGO_ENABLED     cgo setting (default: 0)
  BIN_DIR         Output directory (default: bin)
EOF
}

target="${1:-build}"
case "$target" in
  build)
    do_build "$(binary_name)"
    ;;
  release)
    do_build "$(binary_name)" -ldflags "$(ldflags)"
    ;;
  check)
    "$0" vet
    "$0" test
    ;;
  test)
    log "go test ./..."
    go test ./...
    ;;
  test-race)
    log "go test -race ./..."
    CGO_ENABLED=1 go test -race ./...
    ;;
  vet)
    log "go vet ./..."
    go vet ./...
    ;;
  fmt)
    log "gofmt -w ."
    gofmt -w .
    ;;
  fmt-check)
    unformatted="$(gofmt -l .)"
    if [ -n "$unformatted" ]; then
      printf 'Unformatted Go files:\n%s\n' "$unformatted" >&2
      exit 1
    fi
    log "all Go files are formatted"
    ;;
  clean)
    log "removing $(binary_name)"
    rm -f "$(binary_name)"
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    printf 'Unknown target: %s\n\n' "$target" >&2
    usage >&2
    exit 1
    ;;
esac
