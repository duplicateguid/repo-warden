#!/usr/bin/env bash
#
# check.sh: the fast checks behind `task check-go`, `task check-ui` and
# `task check`, and the macOS check of `task build-arcanum`. They build no
# bundle and no binary, and leave ~/bin, the service and its files alone. They
# write only:
#   - the tools' own caches and state (Go, pnpm, mise and its shims);
#   - the frontend's node_modules;
#   - a temporary directory, which also serves as the home, XDG and temporary
#     directories of the Go tests and is removed at the end.
#
# Usage:
#   scripts/check.sh go './internal/git/...'   # vet and test Go packages
#   scripts/check.sh ui 'src/app/hooks'        # typecheck, then vitest on a path
#   scripts/check.sh all                       # both, whole tree
#   scripts/check.sh darwin                    # vet the Go code for macOS only
#
# All but the last also fail when the generated API types are out of date.
#
# The second argument is relative to projects/arcanum and takes several
# whitespace-separated values. Exit code: 2 for a bad argument, otherwise that
# of the first check that failed.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_DIR="$REPO_ROOT/projects/arcanum"
DIST_DIR="$PROJECT_DIR/internal/server/dist"
API_TYPES=./internal/tsgen
MODE="${1:-}"
WORK_DIR=""
TARGETS=()
RUN_ENV=()
BUILD_FLAGS=()
BUNDLE_ENTRY=""

finish() {
  local status=$? result=passed
  if [ -n "$WORK_DIR" ]; then rm -rf "$WORK_DIR"; fi
  if [ "$status" -ne 0 ]; then result=FAILED; fi
  printf 'check %s: %s, wall time %ss\n' "$MODE" "$result" "$SECONDS"
}

usage_error() {
  echo "ERROR: $1" >&2
  exit 2
}

# Splits $1 on whitespace into TARGETS; $2 is the example shown when it is empty.
parse_targets() {
  # read reports the end of input as a failure even though it filled the array.
  read -r -d '' -a TARGETS <<<"$1" || true
  if [ "${#TARGETS[@]}" -eq 0 ]; then usage_error "nothing to check; pass for example $2"; fi
}

# vitest treats its arguments as filters and ignores one that matches nothing
# as long as another matches, so a mistyped path would go unnoticed.
require_paths() {
  local path
  for path in "$@"; do
    if [[ "$path" = /* || "/$path/" = */../* ]] || [ ! -e "$path" ]; then
      usage_error "$path does not exist in projects/arcanum"
    fi
  done
}

# Runs a command with the versions pinned in mise.toml. A missing tool is an
# error rather than an install: provisioning belongs to `task setup`.
pinned() {
  local mise
  mise="$(command -v mise || echo "$HOME/.local/bin/mise")"
  if ! "$mise" which "$1" >/dev/null 2>&1; then
    echo "ERROR: $1 is not provisioned by mise; run 'task setup'." >&2
    return 1
  fi
  # RUN_ENV reaches only the command: mise finds its own config through XDG too.
  MISE_EXEC_AUTO_INSTALL=false "$mise" exec -- env ${RUN_ENV[@]+"${RUN_ENV[@]}"} "$@"
}

# The Go tests write scan results and notifications, and start gh and copilot.
# Give them their own directories, or they write into those of the running
# service and the user. HOME is needed too: they start login shells, whose
# profile can set these variables back. Go's settings and caches stay the real ones.
isolate_go() {
  local go_settings goenv gocache gomodcache
  go_settings="$(pinned go env GOENV GOCACHE GOMODCACHE)"
  { read -r goenv; read -r gocache; read -r gomodcache; } <<<"$go_settings"
  WORK_DIR="$(mktemp -d)"
  WORK_DIR="$(realpath "$WORK_DIR")"
  mkdir "$WORK_DIR/config" "$WORK_DIR/state" "$WORK_DIR/cache" "$WORK_DIR/data" "$WORK_DIR/home" "$WORK_DIR/tmp"
  RUN_ENV=(
    "GOENV=$goenv" "GOCACHE=$gocache" "GOMODCACHE=$gomodcache"
    "XDG_CONFIG_HOME=$WORK_DIR/config" "XDG_STATE_HOME=$WORK_DIR/state"
    "XDG_CACHE_HOME=$WORK_DIR/cache" "XDG_DATA_HOME=$WORK_DIR/data"
    "COPILOT_HOME=$WORK_DIR/home/.copilot" "HOME=$WORK_DIR/home" "TMPDIR=$WORK_DIR/tmp"
  )
}

# internal/server embeds the UI bundle and does not compile without one. When
# none is built, show the compiler a placeholder through a build overlay, so
# that nothing in the checkout can be mistaken for a real bundle.
overlay_missing_bundle() {
  if [ -f "$DIST_DIR/index.html" ]; then return; fi
  : >"$WORK_DIR/placeholder"
  BUNDLE_ENTRY="\"$DIST_DIR/.gitkeep\":\"$WORK_DIR/placeholder\""
  printf '{"Replace":{%s}}\n' "$BUNDLE_ENTRY" >"$WORK_DIR/overlay.json"
  BUILD_FLAGS=("-overlay=$WORK_DIR/overlay.json")
}

# Vets the code as built for macOS, which nothing else here compiles. Test files
# are left out, since the tests never run there: go vet has no flag for that, but
# a file that an overlay maps to nothing does not exist for it.
vet_darwin() {
  local entries="" file
  if [ -n "$BUNDLE_ENTRY" ]; then entries="$BUNDLE_ENTRY,"; fi
  while IFS= read -r file; do
    entries+="\"$file\":\"\","
  done < <(find "$PROJECT_DIR" -name node_modules -prune -o -name '*_test.go' -print)
  printf '{"Replace":{%s}}\n' "${entries%,}" >"$WORK_DIR/darwin.json"
  echo "Vetting for macOS (GOOS=darwin)"
  # A subshell, so that the target does not reach the commands that follow.
  (
    RUN_ENV+=(GOOS=darwin GOARCH=arm64 CGO_ENABLED=0)
    pinned go vet "-overlay=$WORK_DIR/darwin.json" "$@"
  )
}

check_go() {
  isolate_go
  overlay_missing_bundle
  pinned go vet ${BUILD_FLAGS[@]+"${BUILD_FLAGS[@]}"} "$@"
  vet_darwin "$@"
  # With the API types, which a change to any package can put out of date.
  pinned go test ${BUILD_FLAGS[@]+"${BUILD_FLAGS[@]}"} "$@" "$API_TYPES"
  RUN_ENV=()
}

# The frontend's API types are generated from Go, so that only a Go test can tell
# that one was edited by hand or not generated again.
check_api_types() {
  isolate_go
  pinned go test "$API_TYPES"
  RUN_ENV=()
}

check_ui() {
  # A no-op when node_modules already matches the lockfile.
  pinned pnpm install --frozen-lockfile
  pinned pnpm run typecheck
  pinned pnpm run test "$@"
}

trap finish EXIT
cd "$PROJECT_DIR"

case "$MODE" in
  go)
    parse_targets "${2:-}" "PKG=./internal/git/..."
    check_go "${TARGETS[@]}"
    ;;
  ui)
    parse_targets "${2:-}" "FILES=src/app/hooks"
    require_paths "${TARGETS[@]}"
    check_api_types
    check_ui "${TARGETS[@]}"
    ;;
  darwin)
    isolate_go
    overlay_missing_bundle
    vet_darwin ./...
    ;;
  all)
    check_go ./...
    check_ui
    ;;
  *)
    usage_error "usage: check.sh go|ui|all|darwin [targets]"
    ;;
esac
