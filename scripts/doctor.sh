#!/usr/bin/env bash
#
# doctor.sh — diagnose toolchain/environment problems that have bitten Arcanum
# contributors. Read-only: it never modifies your system, it only reports
# issues and the exact command to fix each one.
#
# Usage:
#   scripts/doctor.sh           # full report (every check, with status)
#   scripts/doctor.sh --quiet   # print only warnings/errors (used by `task setup`)
#
# Exit code: 0 if no hard blockers, 1 if a hard blocker is found (missing mise).
set -uo pipefail

QUIET=0
[ "${1:-}" = "--quiet" ] && QUIET=1

WARN_COUNT=0
ERROR_COUNT=0

# Resolve repo root from this script's location so it works from any CWD.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
FRONTEND_DIR="$REPO_ROOT/projects/arcanum"

c_red()   { printf '\033[0;31m%s\033[0m' "$1"; }
c_yellow(){ printf '\033[0;33m%s\033[0m' "$1"; }
c_green() { printf '\033[0;32m%s\033[0m' "$1"; }

ok()      { [ "$QUIET" -eq 1 ] || printf '  %s %s\n' "$(c_green '✓')" "$1"; }
warn()    { printf '  %s %s\n' "$(c_yellow '⚠')" "$1"; [ -n "${2:-}" ] && printf '      ↳ fix: %s\n' "$2"; WARN_COUNT=$((WARN_COUNT + 1)); }
err()     { printf '  %s %s\n' "$(c_red '✗')" "$1"; [ -n "${2:-}" ] && printf '      ↳ fix: %s\n' "$2"; ERROR_COUNT=$((ERROR_COUNT + 1)); }
section() { [ "$QUIET" -eq 1 ] || printf '\n%s\n' "$1"; }

# Locate mise without assuming it is on PATH.
MISE=""
if command -v mise >/dev/null 2>&1; then
  MISE="$(command -v mise)"
elif [ -x "$HOME/.local/bin/mise" ]; then
  MISE="$HOME/.local/bin/mise"
fi

# ── mise itself ──────────────────────────────────────────────────────────────
section "Toolchain manager (mise)"
if [ -z "$MISE" ]; then
  err "mise is not installed — the toolchain (go/node/pnpm) cannot be provisioned." \
      "curl https://mise.run | sh   (then restart your shell)"
  # mise is a hard blocker: nothing else can be checked meaningfully.
  printf '\n%s\n' "$(c_red "doctor: 1 blocker, ${WARN_COUNT} warning(s).")"
  exit 1
fi
ok "mise found at $MISE"

# Trust: an untrusted mise.toml makes mise error out instead of resolving tools.
if "$MISE" current >/dev/null 2>&1; then
  ok "mise.toml is trusted and parses"
else
  warn "mise cannot read the repo config (likely untrusted mise.toml)." \
       "run 'task setup' (or '$MISE trust' in the repo root)"
fi

# ── Pinned tools are installed at the expected versions ──────────────────────
section "Pinned tools (go, node, pnpm)"
for tool in go node pnpm; do
  if "$MISE" which "$tool" >/dev/null 2>&1; then
    # `go` reports its version via `go version`, not `--version`.
    if [ "$tool" = "go" ]; then
      ver="$("$MISE" exec -- go version 2>/dev/null | head -1)"
    else
      ver="$("$MISE" exec -- "$tool" --version 2>/dev/null | head -1)"
    fi
    ok "$tool provisioned by mise (${ver:-version unknown})"
  else
    warn "$tool is pinned in mise.toml but not installed." "run 'task setup'"
  fi
done

# ── Conflicting / shadowing toolchains ───────────────────────────────────────
# These are the issues that silently break builds on a machine that previously
# used apt-node, nvm, or a custom npm prefix.
section "Conflicting toolchains"

mise_installs="$HOME/.local/share/mise/installs"
check_shadow() {
  local tool="$1" active resolved
  active="$(command -v "$tool" 2>/dev/null || true)"
  [ -z "$active" ] && return
  resolved="$(readlink -f "$active" 2>/dev/null || echo "$active")"
  case "$resolved" in
    "$mise_installs"/*)
      ok "$tool resolves to mise ($active)" ;;
    *)
      warn "$tool on your PATH is NOT mise-managed: $active" \
           "activate mise in your shell (eval \"\$(mise activate bash)\") so its shims take precedence" ;;
  esac
}
check_shadow node
check_shadow pnpm

# apt/system node tends to be stale and shadows mise in non-activated shells.
if command -v dpkg >/dev/null 2>&1 && dpkg -l nodejs 2>/dev/null | grep -q '^ii'; then
  warn "a system (apt) 'nodejs' package is installed — it can shadow mise's node." \
       "sudo apt-get remove -y nodejs npm   (node is managed by mise now)"
fi

# nvm both shadows mise and prints noise to stdout that has broken test capture.
if [ -d "$HOME/.nvm" ] || [ -d "$HOME/.config/nvm" ] || \
   grep -qsE 'NVM_DIR|nvm\.sh' "$HOME/.bashrc" "$HOME/.zshrc" "$HOME/.profile" 2>/dev/null; then
  warn "nvm appears to be installed/initialised — it conflicts with mise-managed node." \
       "remove the NVM_DIR lines from your shell rc and delete ~/.nvm (or ~/.config/nvm)"
fi

# A global npm 'prefix'/'globalconfig' in ~/.npmrc is incompatible with nvm and
# steers pnpm's global bin to the wrong place. This produced the warning banner
# that polluted command output during builds/tests.
if [ -f "$HOME/.npmrc" ] && grep -qE '^[[:space:]]*(prefix|globalconfig)[[:space:]]*=' "$HOME/.npmrc"; then
  # shellcheck disable=SC2088  # ~/.npmrc here is human-readable text, not a path to expand
  warn "~/.npmrc sets 'prefix' and/or 'globalconfig' — incompatible with mise/nvm and pnpm." \
       "remove those lines from \$HOME/.npmrc (mise manages tool locations)"
fi

# ── Stale frontend install (pnpm-major-upgrade deadlock) ─────────────────────
section "Frontend dependencies"
modules_meta="$FRONTEND_DIR/node_modules/.modules.yaml"
if [ -d "$FRONTEND_DIR/node_modules" ]; then
  installed_pnpm="$("$MISE" exec -- pnpm --version 2>/dev/null | head -1)"
  recorded_pnpm=""
  [ -f "$modules_meta" ] && recorded_pnpm="$(grep -E '"?packageManager"?[[:space:]]*:' "$modules_meta" 2>/dev/null | head -1 | sed -E 's/.*pnpm@([0-9]+).*/\1/')"
  if [ -n "$recorded_pnpm" ] && [ -n "$installed_pnpm" ] && [ "${recorded_pnpm}" != "${installed_pnpm%%.*}" ]; then
    warn "node_modules was built by pnpm v$recorded_pnpm but pnpm v${installed_pnpm%%.*} is active (a major mismatch can hang 'pnpm install')." \
         "run 'task reset-frontend'"
  else
    ok "node_modules looks consistent with the active pnpm"
  fi
else
  ok "no node_modules yet (will be created by 'task setup' / 'task dev')"
fi

# ── Login-shell output hygiene ───────────────────────────────────────────────
# Arcanum runs user commands via `bash -l -c ...` so they inherit the developer's
# environment. That makes any output produced by the login-shell startup files
# part of the command's captured output. Greeters (fastfetch/neofetch), terminal
# multiplexer auto-start (zellij/tmux) and readline setup (`bind`, atuin) are the
# usual culprits, and they break tests that assert on a command's exact output.
section "Login-shell output hygiene"
PROBE_TOKEN="__arcanum_doctor_probe__"
PROBE_TIMEOUT=5
PROBE_OUT=""
PROBE_STATUS=0

# A login shell that auto-attaches a multiplexer never returns, so the probe is
# bounded: a status of 124 (timeout) or a signal status means startup blocked.
probe_without_timeout() {
  local tmp pid waited=0
  tmp="$(mktemp)"
  bash -l -c "printf '%s' '$PROBE_TOKEN'" </dev/null >"$tmp" 2>&1 &
  pid=$!
  while [ "$waited" -lt "$PROBE_TIMEOUT" ] && kill -0 "$pid" 2>/dev/null; do
    sleep 1
    waited=$((waited + 1))
  done
  if kill -0 "$pid" 2>/dev/null; then
    # Reap inside the redirect so bash's job control does not print "Killed".
    { kill -9 "$pid" && wait "$pid"; } 2>/dev/null
    PROBE_STATUS=124
  else
    wait "$pid"
    PROBE_STATUS=$?
  fi
  PROBE_OUT="$(cat "$tmp")"
  rm -f "$tmp"
}

run_login_probe() {
  if ! command -v timeout >/dev/null 2>&1; then
    probe_without_timeout
    return
  fi
  PROBE_OUT="$(timeout -k 1 "$PROBE_TIMEOUT" bash -l -c "printf '%s' '$PROBE_TOKEN'" </dev/null 2>&1)"
  PROBE_STATUS=$?
}

run_login_probe
if [ "$PROBE_STATUS" -eq 124 ] || [ "$PROBE_STATUS" -ge 128 ]; then
  warn "'bash -l -c' did not finish within ${PROBE_TIMEOUT}s — your login shell startup blocks (a multiplexer auto-attach such as zellij/tmux, or a prompt for input). Every command arcanum runs would hang the same way." \
       "guard interactive-only startup code with: if [[ \$- == *i* ]]; then ... fi"
elif [ "$PROBE_OUT" = "$PROBE_TOKEN" ]; then
  ok "'bash -l -c' produces no extra output"
else
  # Show a short, readable sample of whatever leaked, with escapes made visible.
  PROBE_NOISE="$(printf '%s' "$PROBE_OUT" | sed "s/$PROBE_TOKEN//" | cat -v | head -3)"
  warn "your login shell writes extra output, which corrupts captured command output and fails tests" \
       "guard interactive-only startup code with: if [[ \$- == *i* ]]; then ... fi"
  printf '      ↳ leaked: %s\n' "$(printf '%s' "$PROBE_NOISE" | head -c 200)"
fi


# ── Summary ──────────────────────────────────────────────────────────────────
if [ "$QUIET" -eq 1 ]; then
  if [ "$WARN_COUNT" -gt 0 ] || [ "$ERROR_COUNT" -gt 0 ]; then
    printf '%s Run %s for details and fixes.\n' "$(c_yellow 'env warnings detected.')" "$(c_green 'task doctor')"
  fi
else
  printf '\n'
  if [ "$ERROR_COUNT" -gt 0 ]; then
    printf '%s\n' "$(c_red "doctor: ${ERROR_COUNT} blocker(s), ${WARN_COUNT} warning(s).")"
  elif [ "$WARN_COUNT" -gt 0 ]; then
    printf '%s\n' "$(c_yellow "doctor: ${WARN_COUNT} warning(s) — see fixes above.")"
  else
    printf '%s\n' "$(c_green 'doctor: all checks passed.')"
  fi
fi

[ "$ERROR_COUNT" -gt 0 ] && exit 1
exit 0
