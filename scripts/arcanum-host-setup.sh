#!/usr/bin/env bash
#
# arcanum-host-setup.sh — perform the one-time privileged setup that Arcanum
# cannot do for itself.
#
# Arcanum runs as an unprivileged systemd *user* service, so day-to-day use
# needs no sudo at all. Exactly three things do need root, once per machine:
#
#   1. Removing a legacy system-wide arcanum.service left by older versions.
#      Only once the replacement user service is already running — until
#      then the legacy unit is the machine's only daemon, and migrating it
#      is `arc daemon install`'s transactional job, not this script's.
#   2. Adding the "arcanum" hostname to /etc/hosts.
#   3. Lowering net.ipv4.ip_unprivileged_port_start so an unprivileged
#      process may bind the port behind a bare arcanum URL, letting the daemon
#      serve it itself with no NAT rule to re-apply after reboot.
#
#      The threshold is set to 80, not 443, because the daemon serves :80 when
#      TLS is disabled and :443 when it is enabled, and the setting must hold
#      for both without a second privileged run when that toggle flips. The
#      cost is that ports 80-1023 become bindable by any unprivileged process
#      on this machine, which is the standard trade for rootless web serving
#      and matches what internal/hostsetup already tells the user to run.
#
# This script is idempotent: it checks each item and exits immediately if
# there is nothing to do, so it is safe to wire into `task dev`. When work is
# needed it caches the sudo credential up front, so you are prompted for your
# password at most once.
#
# Usage:
#   scripts/arcanum-host-setup.sh           # apply what is missing
#   scripts/arcanum-host-setup.sh --check   # report only, change nothing
#
# Exit code: always 0 unless --check finds outstanding work (then 1), so it
# never fails a build. If sudo is unavailable it prints the commands to run.
set -uo pipefail

CHECK_ONLY=0
[ "${1:-}" = "--check" ] && CHECK_ONLY=1

HOSTNAME_ENTRY="arcanum"
LOCALHOST="127.0.0.1"
LEGACY_UNIT="/etc/systemd/system/arcanum.service"
LEGACY_LOGROTATE="/etc/logrotate.d/arcanum"
USER_UNIT="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/arcanum.service"
SYSCTL_CONF="/etc/sysctl.d/99-arcanum-privileged-ports.conf"
PORT_START_PATH="/proc/sys/net/ipv4/ip_unprivileged_port_start"
# Lowest port the daemon ever needs to bind: :80 (TLS off) or :443 (TLS on).
PRIVILEGED_PORT=80

c_green() { printf '\033[0;32m%s\033[0m' "$1"; }
c_yellow() { printf '\033[0;33m%s\033[0m' "$1"; }
c_dim() { printf '\033[2m%s\033[0m' "$1"; }

ok() { printf '  %s %s\n' "$(c_green '✓')" "$1"; }
warn() { printf '  %s %s\n' "$(c_yellow '⚠')" "$1"; }
step() { printf '  %s %s\n' "$(c_dim '›')" "$1"; }

# ─── Detection ──────────────────────────────────────────────────────────────

needs_legacy_removal() { [ -f "$LEGACY_UNIT" ]; }

# user_service_ready reports whether the replacement user service is installed
# and actually running. Until it is, the legacy system service is the machine's
# only daemon and must not be removed.
user_service_ready() {
	[ -f "$USER_UNIT" ] && systemctl --user is-active --quiet arcanum
}

needs_hosts_entry() {
	# Mirrors internal/hostsetup.hostsContainsEntry: strip comments, then look
	# for the hostname as a whole field on a line whose first field is the
	# loopback address. A commented-out entry does not count as present.
	! awk -v ip="$LOCALHOST" -v host="$HOSTNAME_ENTRY" '
		{ sub(/#.*/, "") }
		$1 == ip { for (i = 2; i <= NF; i++) if ($i == host) found = 1 }
		END { exit found ? 0 : 1 }
	' /etc/hosts 2>/dev/null
}

needs_port_permission() {
	local start
	start="$(cat "$PORT_START_PATH" 2>/dev/null)" || return 0
	# A non-numeric or missing value means we cannot prove :$PRIVILEGED_PORT is
	# bindable.
	case "$start" in
	'' | *[!0-9]*) return 0 ;;
	esac
	[ "$PRIVILEGED_PORT" -lt "$start" ]
}

# ─── Reporting ──────────────────────────────────────────────────────────────

# collect_pending fills PENDING with a human label for each outstanding item.
PENDING=()
collect_pending() {
	PENDING=()
	needs_legacy_removal && user_service_ready &&
		PENDING+=("remove the legacy system-wide arcanum service")
	needs_hosts_entry && PENDING+=("add '$LOCALHOST $HOSTNAME_ENTRY' to /etc/hosts")
	needs_port_permission && PENDING+=("allow unprivileged processes to bind ports :$PRIVILEGED_PORT and above (covers both HTTP and HTTPS)")
}

print_manual_instructions() {
	printf '\n'
	step "Run this once to finish the setup:"
	printf '      %s\n\n' "scripts/arcanum-host-setup.sh"
}

# ─── Privileged actions ─────────────────────────────────────────────────────

# ensure_sudo caches the sudo credential so the rest of the script prompts at
# most once. Returns non-zero when sudo is unusable (no tty, not a sudoer, or
# the user declined), which callers treat as "skip, do not fail".
ensure_sudo() {
	if sudo -n true 2>/dev/null; then
		return 0
	fi
	if [ ! -t 0 ]; then
		warn "sudo needs a password but this is not an interactive terminal"
		return 1
	fi
	step "The remaining setup needs root. You will be asked for your password once."
	sudo -v
}

remove_legacy_service() {
	# The replacement must be running before the machine's only working daemon
	# is torn down. `arc daemon install` migrates transactionally — it stages
	# and enables the user unit first and restores the legacy service if the
	# new one fails to start — so when the user service is not up yet, the
	# right move is to leave this to the installer rather than remove it here.
	if ! user_service_ready; then
		warn "the arcanum user service is not running yet — leaving $LEGACY_UNIT in place"
		step "'arc daemon install' (or 'task dev') migrates it once the user service is up"
		return 0
	fi
	step "Removing the legacy system-wide arcanum service..."
	# The unit file must survive any failure here: `arc daemon install` detects
	# it and refuses to start the user daemon on a port the legacy daemon may
	# still hold. Deleting it after a failed stop would hide that conflict.
	if ! sudo systemctl disable arcanum >/dev/null; then
		warn "could not disable the legacy arcanum service — leaving $LEGACY_UNIT in place"
		step "Disable it yourself (sudo systemctl disable arcanum), then re-run this script"
		return 1
	fi
	if ! sudo systemctl stop arcanum >/dev/null; then
		warn "could not stop the legacy arcanum service — leaving $LEGACY_UNIT in place"
		# Put the enabled state back: the service is still running, so it must
		# keep coming up at boot until it can actually be replaced.
		sudo systemctl enable arcanum >/dev/null 2>&1
		step "Stop it yourself (sudo systemctl stop arcanum), then re-run this script"
		return 1
	fi
	sudo rm -f "$LEGACY_UNIT" "$LEGACY_LOGROTATE" || return 1
	sudo systemctl daemon-reload || return 1
	ok "legacy system service removed"
}

add_hosts_entry() {
	step "Adding '$LOCALHOST $HOSTNAME_ENTRY' to /etc/hosts..."
	printf '%s %s\n' "$LOCALHOST" "$HOSTNAME_ENTRY" | sudo tee -a /etc/hosts >/dev/null || return 1
	ok "hosts entry added"
}

allow_privileged_port() {
	step "Allowing unprivileged processes to bind ports :$PRIVILEGED_PORT and above..."
	printf 'net.ipv4.ip_unprivileged_port_start=%s\n' "$PRIVILEGED_PORT" |
		sudo tee "$SYSCTL_CONF" >/dev/null || return 1
	sudo sysctl --system >/dev/null || return 1
	ok "ports :$PRIVILEGED_PORT and above are now bindable (persists across reboots)"
}

apply_pending() {
	local failed=0
	needs_legacy_removal && { remove_legacy_service || failed=1; }
	needs_hosts_entry && { add_hosts_entry || failed=1; }
	needs_port_permission && { allow_privileged_port || failed=1; }
	return "$failed"
}

# ─── Main ───────────────────────────────────────────────────────────────────

main() {
	collect_pending

	if [ "${#PENDING[@]}" -eq 0 ]; then
		[ "$CHECK_ONLY" -eq 1 ] || ok "host setup already complete — nothing to do"
		return 0
	fi

	printf '\n  %s\n' "$(c_dim 'Arcanum one-time host setup')"
	for item in "${PENDING[@]}"; do
		warn "$item"
	done

	if [ "$CHECK_ONLY" -eq 1 ]; then
		print_manual_instructions
		return 1
	fi

	if ! ensure_sudo; then
		print_manual_instructions
		return 0
	fi

	if ! apply_pending; then
		warn "some steps did not complete; re-run scripts/arcanum-host-setup.sh"
		return 0
	fi

	printf '\n'
	ok "host setup complete — arcanum needs no further privileged steps"
}

main
