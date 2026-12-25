#!/usr/bin/env bash
#
# arcanum-tunnel.sh — open an SSH tunnel from your laptop to the Arcanum
# dashboard running (loopback-only) on a teammate VM, then browse it locally.
#
# The dashboard listens on 127.0.0.1:443 on the VM, so it is only reachable
# through a tunnel. This forwards your local port to it.
#
# Usage:
#   scripts/arcanum-tunnel.sh -H <vm-host> [-u user] [-p local-port] [-i key]
#   scripts/arcanum-tunnel.sh -H <vm-host> --print-config   # emit ~/.ssh/config block
#
# Examples:
#   scripts/arcanum-tunnel.sh -H vm.example.com
#   #  → tunnel up; open https://localhost:8443
#
# Options:
#   -H <host>        VM hostname or IP                    (required)
#   -u <user>        SSH user on the VM                   (default: arctunnel)
#   -p <port>        local port to listen on              (default: 8443)
#   -i <identity>    SSH private key file                 (optional)
#   --print-config   print a ~/.ssh/config snippet and exit
#   -h, --help       show this help
set -uo pipefail

REMOTE_USER="arctunnel"
LOCAL_PORT="8443"
DASH_PORT="443"
HOST=""
IDENTITY=""
PRINT_CONFIG=0

c_green() { printf '\033[0;32m%s\033[0m' "$1"; }
c_red()   { printf '\033[0;31m%s\033[0m' "$1"; }
die()     { printf '  %s %s\n' "$(c_red '✗')" "$1" >&2; exit 1; }

usage() { sed -n '2,28p' "$0" | sed 's/^# \{0,1\}//'; }

while [ $# -gt 0 ]; do
  case "$1" in
    -H) HOST="${2:-}"; shift 2 ;;
    -u) REMOTE_USER="${2:-}"; shift 2 ;;
    -p) LOCAL_PORT="${2:-}"; shift 2 ;;
    -i) IDENTITY="${2:-}"; shift 2 ;;
    --print-config) PRINT_CONFIG=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option '$1' — run '$0 --help'" ;;
  esac
done

[ -n "$HOST" ] || { usage; die "missing required -H <host>"; }

if [ "$PRINT_CONFIG" -eq 1 ]; then
  cat <<EOF
Host arcanum-vm
  HostName $HOST
  User $REMOTE_USER
  LocalForward $LOCAL_PORT 127.0.0.1:$DASH_PORT
  ExitOnForwardFailure yes${IDENTITY:+
  IdentityFile $IDENTITY}

# Then: ssh -N arcanum-vm   →   open https://localhost:$LOCAL_PORT
EOF
  exit 0
fi

ssh_args=(-N -o ExitOnForwardFailure=yes -L "$LOCAL_PORT:127.0.0.1:$DASH_PORT")
[ -n "$IDENTITY" ] && ssh_args+=(-i "$IDENTITY")
ssh_args+=("$REMOTE_USER@$HOST")

printf '  %s tunnel up — open %s  (Ctrl-C to close)\n' \
  "$(c_green '✓')" "https://localhost:$LOCAL_PORT"
printf '  %s expect a certificate-name warning (the cert is for "arcanum"/"localhost")\n\n' \
  "$(c_green 'i')"

exec ssh "${ssh_args[@]}"
