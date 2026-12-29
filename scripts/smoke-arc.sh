#!/usr/bin/env bash
#
# smoke-arc.sh: checks that a built arc binary runs on this machine. CI runs it
# on macOS, where nothing else starts the binary. It checks that:
#   - `arc --version` prints a version;
#   - `arc daemon --help` lists the commands that this platform has;
#   - `arc daemon foreground` answers GET /api/health over TLS;
#   - GET /api/version reports that version and this platform's capabilities.
#
# Usage:
#   scripts/smoke-arc.sh <path to arc> <linux|darwin>
#
# Safe to run next to an installed arcanum. arc gets a temporary home, an
# environment without the caller's variables, and a port of its own. It neither
# stops the service, opens a browser, updates itself, reaps zellij sessions nor
# changes the trust store.
#
# Runs under the bash 3.2 of macOS. Needs curl and jq. Exit code: 2 for a bad
# argument, 1 for a failed check.
set -euo pipefail

STARTUP_SECONDS=60
STOP_SECONDS=15
SERVICE_COMMAND=start
FOREGROUND_COMMAND=foreground

ARC=""
PLATFORM="${2:-}"
WORK_DIR=""
ARC_PID=""
VERSION=""
ADDRESS=127.0.0.1
PORT=$((20000 + RANDOM % 10000))

usage_error() {
  echo "ERROR: $1" >&2
  echo "usage: smoke-arc.sh <path to arc> <linux|darwin>" >&2
  exit 2
}

fail() {
  echo "FAILED: $1" >&2
  exit 1
}

is_running() { kill -0 "$ARC_PID" 2>/dev/null; }

# Asks arc to stop, and kills it if it has not after STOP_SECONDS.
stop_arc() {
  local deadline=$((SECONDS + STOP_SECONDS))
  if [ -z "$ARC_PID" ]; then return; fi
  kill -TERM "$ARC_PID" 2>/dev/null || true
  while is_running && [ "$SECONDS" -lt "$deadline" ]; do sleep 0.2; done
  if is_running; then kill -KILL "$ARC_PID" 2>/dev/null || true; fi
  wait "$ARC_PID" 2>/dev/null || true
}

finish() {
  local status=$?
  stop_arc
  if [ "$status" -ne 0 ] && [ -s "$WORK_DIR/arc.log" ]; then
    echo "--- output of arc daemon $FOREGROUND_COMMAND" >&2
    cat "$WORK_DIR/arc.log" >&2
  fi
  rm -rf "$WORK_DIR"
}

# Runs arc with nothing of the caller's environment. With INVOCATION_ID, which
# systemd sets for a service, the foreground daemon takes itself for the service:
# otherwise it would stop the installed one and open a browser. The exec makes $!
# the process of arc when this runs in the background, and ends the shell
# otherwise: only call it in the background or in a command substitution.
isolated_arc() {
  exec env -i PATH=/usr/bin:/bin:/usr/sbin:/sbin LANG=C HOME="$WORK_DIR/home" \
    TMPDIR="$WORK_DIR/tmp" INVOCATION_ID=smoke-test "$ARC" "$@"
}

prepare_home() {
  local config_dir="$WORK_DIR/home/.config/arcanum"
  mkdir -p "$config_dir" "$WORK_DIR/tmp"
  cat >"$config_dir/config.yaml" <<YAML
listen_address: $ADDRESS
auto_update: false
refresh_interval: 0
zellij_reap_interval_minutes: 0
tls:
  enabled: true
YAML
}

check_version() {
  local output
  output="$(isolated_arc --version)" || fail "arc --version exited with an error"
  VERSION="$(awk '$1 == "arc" && $2 == "version" { print $3 }' <<<"$output")"
  if [ -z "$VERSION" ]; then fail "arc --version printed no version: $output"; fi
  echo "ok: arc --version: $VERSION"
}

# Prints the names of the commands that the help text on stdin lists.
listed_commands() {
  awk '/^Available Commands:/ { listing = 1; next } /^$/ { listing = 0 } listing { print $1 }'
}

check_daemon_commands() {
  local help commands service_listed=false want=false
  help="$(isolated_arc daemon --help)" || fail "arc daemon --help exited with an error"
  commands="$(listed_commands <<<"$help")"
  if ! grep -qx "$FOREGROUND_COMMAND" <<<"$commands"; then
    fail "arc daemon --help does not list $FOREGROUND_COMMAND: $help"
  fi
  if grep -qx "$SERVICE_COMMAND" <<<"$commands"; then service_listed=true; fi
  if [ "$PLATFORM" = linux ]; then want=true; fi
  if [ "$service_listed" != "$want" ]; then
    fail "arc daemon --help lists $SERVICE_COMMAND: $service_listed, want $want on $PLATFORM"
  fi
  echo "ok: arc daemon --help lists: $(tr '\n' ' ' <<<"$commands")"
}

# GETs a path from the daemon, trusting only the certificate authority it made in
# the temporary home: no other server on the port can answer in its place.
get() {
  curl --silent --show-error --fail --max-time 5 --noproxy '*' \
    --cacert "$WORK_DIR/home/.config/arcanum/tls/ca.pem" \
    --resolve "localhost:$PORT:$ADDRESS" "https://localhost:$PORT$1"
}

start_daemon() {
  local deadline=$((SECONDS + STARTUP_SECONDS))
  isolated_arc daemon "$FOREGROUND_COMMAND" --port "$PORT" >"$WORK_DIR/arc.log" 2>&1 &
  ARC_PID=$!
  until get /api/health >"$WORK_DIR/health.json" 2>"$WORK_DIR/curl.log"; do
    if ! is_running; then fail "arc daemon $FOREGROUND_COMMAND ended by itself"; fi
    if [ "$SECONDS" -ge "$deadline" ]; then
      fail "no answer from /api/health in ${STARTUP_SECONDS}s: $(cat "$WORK_DIR/curl.log")"
    fi
    sleep 0.5
  done
  if ! jq -e '.status == "ok"' "$WORK_DIR/health.json" >/dev/null; then
    fail "unexpected answer from /api/health: $(cat "$WORK_DIR/health.json")"
  fi
  echo "ok: GET /api/health"
}

# Linux has every capability and macOS none: see internal/platform.
check_capabilities() {
  local answer supported=false
  if [ "$PLATFORM" = linux ]; then supported=true; fi
  answer="$(get /api/version)" || fail "no answer from /api/version"
  if ! jq -e --arg version "$VERSION" --arg os "$PLATFORM" --argjson supported "$supported" '
    .version == $version and .capabilities.os == $os and
    (.capabilities | [.service_management, .in_app_update, .bare_url, .zellij_reaper]
      | all(. == $supported))' <<<"$answer" >/dev/null; then
    fail "unexpected answer from /api/version for $VERSION on $PLATFORM: $answer"
  fi
  echo "ok: GET /api/version: $answer"
}

if [ "$#" -ne 2 ]; then usage_error "expected two arguments"; fi
case "$PLATFORM" in
  # On an address other than 127.0.0.1 arc does not try to bind port 443, which
  # belongs to an installed arcanum. macOS has only 127.0.0.1, and there arc
  # does not try.
  linux) ADDRESS=127.0.0.2 ;;
  darwin) ;;
  *) usage_error "unknown platform '$PLATFORM'" ;;
esac
if [ ! -f "$1" ] || [ ! -x "$1" ]; then usage_error "$1 is not an executable file"; fi
ARC="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"

WORK_DIR="$(mktemp -d)"
trap finish EXIT
prepare_home
check_version
check_daemon_commands
start_daemon
check_capabilities
