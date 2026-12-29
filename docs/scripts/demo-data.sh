#!/usr/bin/env bash
# Builds and serves the demo data behind the documentation screenshots.
#
#   demo-data.sh build <scratch-dir> <arc>    create the demo home
#   demo-data.sh serve <scratch-dir> [port]   run the dashboard on it (default 18420)
#   demo-data.sh run <scratch-dir> <cmd...>   run a command in the demo home
#
# <arc> is a locally built arc binary with the frontend embedded. Everything is
# written below <scratch-dir>, which must be new or made by this script.
#
# Every arc process runs in a bubblewrap sandbox that sees only /usr, the
# scratch directory (as /home/demo) and its own /etc, /run, /tmp and process
# list. It therefore cannot reach your home, your systemd services, your
# terminal sessions or your credentials. Only the network is shared, so that a
# browser can open the port. gh, gol, kubectl and helm are stubs that print
# canned JSON; no request is made to GitHub or to a cluster.
#
# The screenshots in docs/static/screenshots are 1600 px wide, taken in a fresh
# browser profile with these localStorage keys set before the page loads:
#   arcanum-appearance = {"skin":"tarot"}   ("ledger" for familiars-ledger.jpg)
#   arcanum-theme      = arcanum
# Take stats.jpg first: every page you open is counted there.
#
# Needs Linux with bwrap, git and /usr/bin/python3. Dates are relative to the
# time of the build, so build again before taking new screenshots.
set -euo pipefail

readonly MARKER=.arcanum-demo
readonly DEMO_HOME=/home/demo
readonly DEFAULT_PORT=18420
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly SCRIPT_DIR
readonly GENERATOR="$SCRIPT_DIR/demo-generate.py"
readonly CLUSTERS_ASPECT="$SCRIPT_DIR/../../plugins/aspects/clusters/aspect.yaml"
readonly STATS_FIXTURE="$SCRIPT_DIR/../../projects/arcanum/internal/golemstats/testdata/stats-v1.json"

die() { echo "demo-data: $*" >&2; exit 1; }

usage() { sed -n '4,6s/^# *//p' "${BASH_SOURCE[0]}" >&2; exit 2; }

# sandbox <scratch-dir> <command...> runs a command that sees only demo data.
sandbox() {
  local root=$1 dir
  shift
  local args=(
    --unshare-user --unshare-pid --unshare-uts --unshare-ipc --die-with-parent
    --hostname arcanum-demo --clearenv
    --proc /proc --dev /dev --tmpfs /tmp --tmpfs /run
    --ro-bind /usr /usr --ro-bind "$root/etc" /etc
    --bind "$root/home" "$DEMO_HOME" --chdir "$DEMO_HOME"
    --setenv HOME "$DEMO_HOME" --setenv USER demo --setenv LOGNAME demo
    --setenv PATH "$DEMO_HOME/bin:/usr/bin" --setenv SHELL /bin/bash
    --setenv LANG C.UTF-8 --setenv TERM xterm-256color
    # Marks the daemon as a service, so it neither stops one nor opens a browser.
    --setenv INVOCATION_ID demo
    # Nothing of these exists outside the sandbox: zellij finds no session to reap.
    --setenv XDG_RUNTIME_DIR /run --setenv ZELLIJ_SOCKET_DIR /run/zellij --setenv TMPDIR /tmp
  )
  for dir in bin sbin lib lib64; do
    if [ -L "/$dir" ]; then
      args+=(--symlink "$(readlink "/$dir")" "/$dir")
    elif [ -d "/$dir" ]; then
      args+=(--ro-bind "/$dir" "/$dir")
    fi
  done
  bwrap "${args[@]}" "$@"
}

prepare_root() {
  local root=$1
  if [ -e "$root" ] && [ -n "$(ls -A "$root")" ] && [ ! -e "$root/$MARKER" ]; then
    die "$root is not empty and was not made by this script"
  fi
  mkdir -p "$root"
  touch "$root/$MARKER"
  rm -rf "${root:?}/home" "${root:?}/etc"
  mkdir -p "$root/home/bin" "$root/etc"
  printf 'demo:x:%s:%s:Demo:%s:/bin/bash\n' "$(id -u)" "$(id -g)" "$DEMO_HOME" >"$root/etc/passwd"
  printf 'demo:x:%s:\n' "$(id -g)" >"$root/etc/group"
  echo '127.0.0.1 localhost arcanum-demo' >"$root/etc/hosts"
}

write_stubs() {
  local bin=$1/home/bin
  cat >"$bin/gh" <<'STUB'
#!/bin/bash
data=$HOME/.demo/gh
case "$1 $2" in
  "api graphql")
    for role in review-requested assignee author; do
      if [[ "$*" == *"$role:@me"* ]]; then exec cat "$data/search-$role.json"; fi
    done ;;
  "pr view")
    file=$data/$(basename "$(git remote get-url origin)" .git)/${3//\//_}.json
    if [ -f "$file" ]; then exec cat "$file"; fi
    echo "no pull requests found for branch \"$3\"" >&2 ;;
esac
exit 1
STUB
  cat >"$bin/gol" <<'STUB'
#!/bin/bash
case "$1" in
  stats) file=$HOME/.demo/gol/$(basename "$PWD").json
         if [ -f "$file" ]; then exec cat "$file"; fi; exit 1 ;;
  cluster) exec cat "$HOME/.demo/gol/cluster.json" ;;
  repo-version) sed -n 's/^\(major\|minor\|patch\): *//p' version.yaml | paste -sd. ;;
esac
STUB
  cat >"$bin/kubectl" <<'STUB'
#!/bin/bash
# Called as: kubectl --context <name> <get|top> <kind> ...
exec cat "$HOME/.demo/kube/$3-$4"
STUB
  cat >"$bin/helm" <<'STUB'
#!/bin/bash
exec cat "$HOME/.demo/kube/helm-list"
STUB
  printf '#!/bin/bash\nexit 1\n' | tee "$bin/systemctl" "$bin/xdg-open" >/dev/null
  chmod +x "$bin"/*
}

# Starts one idle process per session, since a session is listed only while its
# process is alive, then runs the dashboard.
write_launcher() {
  cat >"$1/home/.demo/serve.sh" <<'SH'
#!/bin/bash
set -euo pipefail
mkdir -p "$HOME/.claude/sessions"
rm -f "$HOME"/.claude/sessions/*.json
for file in "$HOME"/.demo/sessions/*.json; do
  sleep infinity &
  sed "s/\"pid\": 0/\"pid\": $!/" "$file" >"$HOME/.claude/sessions/$!.json"
done
exec arc daemon foreground --port "$1"
SH
}

build() {
  local root=$1 arc=$2
  [ -x "$arc" ] || die "$arc is not an executable arc binary"
  local input
  for input in "$GENERATOR" "$STATS_FIXTURE" "$CLUSTERS_ASPECT"; do
    [ -f "$input" ] || die "missing $input"
  done
  prepare_root "$root"
  mkdir -p "$root/home/.demo"
  cp "$arc" "$root/home/bin/arc"
  cp "$STATS_FIXTURE" "$root/home/.demo/stats-fixture.json"
  cp "$CLUSTERS_ASPECT" "$root/home/.demo/clusters-aspect.yaml"
  write_stubs "$root"
  # The generator runs inside the sandbox, so it cannot write anywhere else.
  cp "$GENERATOR" "$root/home/.demo/generate.py"
  write_launcher "$root"
  sandbox "$root" /usr/bin/python3 "$DEMO_HOME/.demo/generate.py"
  sandbox "$root" arc scan "$DEMO_HOME/code"
  echo "Demo home ready in $root"
}

serve() {
  local root=$1 port=$2
  [ -e "$root/$MARKER" ] || die "$root has no demo data; run build first"
  sandbox "$root" /bin/bash "$DEMO_HOME/.demo/serve.sh" "$port"
}

run() {
  local root=$1
  shift
  [ -e "$root/$MARKER" ] || die "$root has no demo data; run build first"
  sandbox "$root" "$@"
}

[ $# -ge 2 ] || usage
command -v bwrap >/dev/null || die "bwrap (bubblewrap) is required"
case "$1" in
  build) [ $# -eq 3 ] || usage; build "$(realpath -m "$2")" "$(realpath "$3")" ;;
  serve) serve "$(realpath -m "$2")" "${3:-$DEFAULT_PORT}" ;;
  run) [ $# -ge 3 ] || usage; root=$(realpath -m "$2"); shift 2; run "$root" "$@" ;;
  *) usage ;;
esac
