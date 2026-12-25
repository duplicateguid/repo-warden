#!/usr/bin/env bash
#
# arcanum-tunnel-admin.sh — manage forward-only SSH access so teammates can
# tunnel to the loopback-bound Arcanum dashboard (127.0.0.1:443) on this VM.
#
# Run this ON THE VM, as root (or via sudo). It creates a dedicated, shell-less
# "tunnel" user whose SSH keys can do nothing except a local port-forward to the
# dashboard — no shell, no PTY, no agent/X11, no remote (-R) forwards.
#
# Usage:
#   sudo scripts/arcanum-tunnel-admin.sh setup
#   sudo scripts/arcanum-tunnel-admin.sh add <name> <pubkey-string | path/to/key.pub>
#   sudo scripts/arcanum-tunnel-admin.sh remove <name>
#   sudo scripts/arcanum-tunnel-admin.sh list
#
# Environment overrides:
#   ARC_TUNNEL_USER   tunnel account name        (default: arctunnel)
#   ARC_DASH_PORT     dashboard loopback port    (default: 443)
#
# Teammates then connect with scripts/arcanum-tunnel.sh (or plain `ssh -N -L`).
set -uo pipefail

TUNNEL_USER="${ARC_TUNNEL_USER:-arctunnel}"
DASH_HOST="127.0.0.1"
DASH_PORT="${ARC_DASH_PORT:-443}"
SSHD_DROPIN="/etc/ssh/sshd_config.d/arctunnel.conf"

# Forward-only key options. `restrict` disables everything, then we re-enable
# just port-forwarding and confine the local (-L) destination to the dashboard.
KEY_OPTS="restrict,port-forwarding,permitopen=\"${DASH_HOST}:${DASH_PORT}\""

c_red()   { printf '\033[0;31m%s\033[0m' "$1"; }
c_yellow(){ printf '\033[0;33m%s\033[0m' "$1"; }
c_green() { printf '\033[0;32m%s\033[0m' "$1"; }

ok()   { printf '  %s %s\n' "$(c_green '✓')" "$1"; }
warn() { printf '  %s %s\n' "$(c_yellow '⚠')" "$1"; }
err()  { printf '  %s %s\n' "$(c_red '✗')" "$1" >&2; }
die()  { err "$1"; exit 1; }

require_root() {
  [ "$(id -u)" -eq 0 ] || die "must run as root — try: sudo $0 $*"
}

ak_path() { printf '/home/%s/.ssh/authorized_keys' "$TUNNEL_USER"; }

reload_sshd() {
  if systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null; then
    ok "reloaded sshd"
  else
    warn "could not reload sshd automatically — reload it manually"
  fi
}

# ── setup ────────────────────────────────────────────────────────────────────
ensure_user() {
  if id "$TUNNEL_USER" >/dev/null 2>&1; then
    ok "user '$TUNNEL_USER' already exists"
  else
    useradd --create-home --shell /usr/sbin/nologin "$TUNNEL_USER" \
      || die "failed to create user '$TUNNEL_USER'"
    ok "created shell-less user '$TUNNEL_USER'"
  fi
}

ensure_ssh_files() {
  local ssh_dir ak
  ssh_dir="/home/$TUNNEL_USER/.ssh"
  ak="$(ak_path)"
  install -d -m 700 -o "$TUNNEL_USER" -g "$TUNNEL_USER" "$ssh_dir"
  [ -f "$ak" ] || install -m 600 -o "$TUNNEL_USER" -g "$TUNNEL_USER" /dev/null "$ak"
  ok "authorized_keys ready at $ak"
}

write_sshd_dropin() {
  cat >"$SSHD_DROPIN" <<EOF
# Managed by arcanum-tunnel-admin.sh — forward-only access for '$TUNNEL_USER'.
Match User $TUNNEL_USER
    AllowTcpForwarding local
    X11Forwarding no
    AllowAgentForwarding no
    PermitTTY no
    ForceCommand /usr/sbin/nologin
    PermitOpen ${DASH_HOST}:${DASH_PORT}
EOF
  ok "wrote sshd drop-in $SSHD_DROPIN"

  if ! grep -rqs 'sshd_config.d/\*.conf' /etc/ssh/sshd_config; then
    warn "your /etc/ssh/sshd_config may not Include sshd_config.d/*.conf — verify the drop-in is loaded"
  fi

  if sshd -t 2>/dev/null; then
    ok "sshd config validates"
    reload_sshd
  else
    die "sshd -t failed; review $SSHD_DROPIN before reloading sshd"
  fi
}

cmd_setup() {
  ensure_user
  ensure_ssh_files
  write_sshd_dropin
  printf '\n%s\n' "Setup complete. Add teammates with: sudo $0 add <name> <key.pub>"
}

# ── add / remove / list ──────────────────────────────────────────────────────
valid_name() { printf '%s' "$1" | grep -Eq '^[A-Za-z0-9_.-]+$'; }

resolve_key() {
  # Echo the raw public key from either a file path or an inline string.
  local arg="$1"
  if [ -f "$arg" ]; then
    cat "$arg"
  else
    printf '%s' "$arg"
  fi
}

cmd_add() {
  local name="${1:-}" keyarg="${2:-}" ak key marker
  if [ -z "$name" ] || [ -z "$keyarg" ]; then
    die "usage: $0 add <name> <pubkey | path/to/key.pub>"
  fi
  valid_name "$name" || die "name '$name' must match [A-Za-z0-9_.-]"

  key="$(resolve_key "$keyarg" | head -1 | tr -d '\r')"
  printf '%s' "$key" | grep -Eq '^(ssh-(ed25519|rsa)|ecdsa-|sk-)' \
    || die "that does not look like an SSH public key"

  ak="$(ak_path)"
  [ -f "$ak" ] || die "authorized_keys not found — run '$0 setup' first"
  marker="arctunnel-$name"

  if grep -q "$marker" "$ak"; then
    warn "replacing existing key for '$name'"
    grep -v "$marker" "$ak" >"$ak.tmp" && mv "$ak.tmp" "$ak"
  fi

  printf '%s %s %s\n' "$KEY_OPTS" "$key" "$marker" >>"$ak"
  chown "$TUNNEL_USER:$TUNNEL_USER" "$ak"
  chmod 600 "$ak"
  ok "added forward-only key for '$name'"
}

cmd_remove() {
  local name="${1:-}" ak marker
  [ -n "$name" ] || die "usage: $0 remove <name>"
  ak="$(ak_path)"
  [ -f "$ak" ] || die "authorized_keys not found"
  marker="arctunnel-$name"

  grep -q "$marker" "$ak" || die "no key found for '$name'"
  grep -v "$marker" "$ak" >"$ak.tmp" && mv "$ak.tmp" "$ak"
  chown "$TUNNEL_USER:$TUNNEL_USER" "$ak"
  chmod 600 "$ak"
  ok "removed '$name' — terminate any live session with: pkill -u $TUNNEL_USER"
}

cmd_list() {
  local ak
  ak="$(ak_path)"
  [ -f "$ak" ] || die "authorized_keys not found — run '$0 setup' first"
  printf '%s\n' "Teammates with tunnel access:"
  if grep -oq 'arctunnel-[A-Za-z0-9_.-]\+' "$ak"; then
    grep -o 'arctunnel-[A-Za-z0-9_.-]\+' "$ak" | sed 's/^arctunnel-/  • /'
  else
    printf '%s\n' "  (none yet)"
  fi
}

main() {
  local sub="${1:-}"
  shift || true
  case "$sub" in
    setup)  require_root "$@"; cmd_setup ;;
    add)    require_root "$@"; cmd_add "$@" ;;
    remove) require_root "$@"; cmd_remove "$@" ;;
    list)   cmd_list "$@" ;;
    ""|-h|--help|help)
      sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
      ;;
    *) die "unknown command '$sub' — run '$0 --help'" ;;
  esac
}

main "$@"
