#!/usr/bin/env bash
#
# perf-baseline.sh: measures a built Arcanum, for comparison across changes.
# It prints, as Markdown:
#   - the sizes of the files a page loads at start-up, raw and gzipped;
#   - the response headers of one of them;
#   - the response times of the main endpoints against the demo data.
#
# Usage:
#   scripts/perf-baseline.sh <scratch-dir>
#
# Run `task build-arcanum` first: this reads its binary and its UI bundle.
# <scratch-dir> is for the demo data, so it must be new or made by
# docs/scripts/demo-data.sh, whose sandbox keeps the server away from your home
# and your running service. Set SAMPLES to change the requests per endpoint.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
readonly REPO_ROOT
readonly DIST="$REPO_ROOT/projects/arcanum/internal/server/dist"
readonly BINARY="$REPO_ROOT/artifacts/projects/arcanum/arc"
readonly DEMO="$REPO_ROOT/docs/scripts/demo-data.sh"
readonly SAMPLES="${SAMPLES:-20}"
readonly DEMO_REPO=home-demo-code-lantern-service
readonly PLAIN_REPO=home-demo-code-ember-cli

SERVER_PID=""

die() { echo "perf-baseline: $*" >&2; exit 1; }

# The demo server dies with the script that runs it, so only that one is stopped.
stop_server() {
  if [ -n "$SERVER_PID" ]; then kill "$SERVER_PID" 2>/dev/null || true; fi
}

# The files index.html names, which the browser fetches before anything renders.
startup_files() {
  grep -oE '(src|href)="/assets/[^"]+"' "$DIST/index.html" | sed -E 's/^[a-z]+="\/(.*)"$/\1/'
}

asset_sizes() {
  local file raw packed total_raw=0 total_packed=0
  printf '### Start-up assets\n\n| File | Bytes | Gzipped |\n|---|---:|---:|\n'
  while read -r file; do
    raw=$(stat -c %s "$DIST/$file")
    packed=$(gzip -9 -c "$DIST/$file" | wc -c)
    total_raw=$((total_raw + raw))
    total_packed=$((total_packed + packed))
    printf '| %s | %s | %s |\n' "${file#assets/}" "$raw" "$packed"
  done < <(startup_files)
  printf '| **total** | %s | %s |\n\n' "$total_raw" "$total_packed"
}

free_port() {
  /usr/bin/python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'
}

wait_for_server() {
  curl --silent --fail --retry 50 --retry-delay 0 --retry-max-time 20 --retry-connrefused \
    --output /dev/null "$1/api/health" || die "the demo server did not start"
}

# timing <label> <token> <url> prints the first request, then the median, lowest
# and highest of the SAMPLES that follow it.
timing() {
  local label=$1 token=$2 url=$3 first i
  local -a times=()
  first=$(request_ms "$token" "$url")
  for ((i = 0; i < SAMPLES; i++)); do
    times+=("$(request_ms "$token" "$url")")
  done
  printf '%s\n' "${times[@]}" | sort -g | awk -v label="$label" -v first="$first" '
    { v[NR] = $1 }
    END {
      median = NR % 2 ? v[(NR + 1) / 2] : (v[NR / 2] + v[NR / 2 + 1]) / 2
      printf "| %s | %s | %.1f | %s | %s |\n", label, first, median, v[1], v[NR]
    }'
}

request_ms() {
  curl --silent --fail --output /dev/null --write-out '%{time_total}' \
    --header "Authorization: Bearer $1" "$2" | awk '{ printf "%.1f", $1 * 1000 }'
}

response_headers() {
  local file
  file=$(startup_files | grep -E '^assets/vendor-.*\.js$')
  printf '### Headers of %s\n\n```\n' "${file#assets/}"
  curl --silent --fail --header 'Accept-Encoding: gzip, br' --dump-header - --output /dev/null "$1/$file" |
    tr -d '\r' | grep -v '^Date:' | sed '/^$/d'
  printf '```\n\n'
}

endpoint_times() {
  local base=$1 token=$2
  printf '### Endpoint times (ms)\n\n| Request | First | Median of %s | Min | Max |\n|---|---:|---:|---:|---:|\n' "$SAMPLES"
  timing 'GET /api/repos' "$token" "$base/api/repos"
  timing 'GET /api/prs?refresh=true' "$token" "$base/api/prs?refresh=true"
  timing 'GET /api/prs (cached)' "$token" "$base/api/prs"
  timing 'card mount, 5 linked worktrees, with a pull request' "$token" \
    "$base/api/repos/$DEMO_REPO/pr?branch=feat/theme-picker"
  timing 'card mount, 5 linked worktrees, without one' "$token" "$base/api/repos/$DEMO_REPO/pr?branch=main"
  timing 'card mount, no linked worktree' "$token" "$base/api/repos/$PLAIN_REPO/pr?branch=main"
}

main() {
  [ $# -eq 1 ] || die "usage: scripts/perf-baseline.sh <scratch-dir>"
  [ -x "$BINARY" ] && [ -f "$DIST/index.html" ] || die "run task build-arcanum first"
  local scratch=$1 port base token

  asset_sizes
  "$DEMO" build "$scratch" "$BINARY" >&2
  port=$(free_port)
  base="http://localhost:$port"
  trap stop_server EXIT
  "$DEMO" serve "$scratch" "$port" >"$scratch/server.log" 2>&1 &
  SERVER_PID=$!
  wait_for_server "$base"
  token=$(curl --silent --fail "$base/" | grep -oE 'arc-auth-token" content="[0-9a-f]+' | sed 's/.*content="//')
  [ -n "$token" ] || die "no auth token in the dashboard page"

  response_headers "$base"
  endpoint_times "$base" "$token"
}

main "$@"
