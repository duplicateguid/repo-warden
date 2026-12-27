#!/usr/bin/env bash
# Records the output of arc commands for the CLI pages of the documentation.
#
#   cli-output.sh <scratch-dir> <arc>
#
# <arc> is a locally built arc binary. Each command runs for real, in a terminal
# 100 columns wide, inside the sandbox of demo-data.sh, on a small set of made-up
# repositories whose remotes are bare repositories in the same sandbox. Nothing
# reaches GitHub, your home or your services. The coloured output is written to
# docs/assets/cli/<name>.html, which a page includes with {{< cli "<name>" >}}.
#
# Every recording starts from the same state, so they can be made in any order.
# Needs what demo-data.sh needs, and util-linux `script`.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly SCRIPT_DIR
readonly DEMO="$SCRIPT_DIR/demo-data.sh"
readonly OUT="$SCRIPT_DIR/../assets/cli"
readonly COLUMNS_WIDE=100

[ $# -eq 2 ] || { sed -n '4s/^# *//p' "${BASH_SOURCE[0]}" >&2; exit 2; }
ROOT=$(realpath -m "$1")
readonly ROOT

inside() { bash "$DEMO" run "$ROOT" "$@"; }

write_fixture() {
  cat >"$ROOT/home/bin/demo-ssh" <<'SH'
#!/bin/bash
# Stands in for ssh: git asks for "git-upload-pack '<org>/<repo>.git'" on some
# host, and gets the bare repository of that name in ~/.remotes instead.
cd "$HOME/.remotes" && exec /bin/sh -c "${*: -1}"
SH
  cat >"$ROOT/home/bin/gh" <<'SH'
#!/bin/bash
data=$HOME/.demo/gh
case "$1 $2" in
  "pr view")
    file=$data/$(basename "$(git remote get-url origin)" .git)/${3//\//_}.json
    if [ -f "$file" ]; then exec cat "$file"; fi
    echo "no pull requests found for branch \"$3\"" >&2 ;;
  "api repos/"*) exec cat "$data/latest-release" ;;
esac
exit 1
SH
  # The service commands only need to succeed.
  printf '#!/bin/bash\nexit 0\n' | tee "$ROOT/home/bin/systemctl" "$ROOT/home/bin/loginctl" >/dev/null
  chmod +x "$ROOT/home/bin"/*
  cat >"$ROOT/home/.demo/cli-fixture.py" <<'PY'
import datetime as dt
import json
import os
import pathlib
import shutil
import subprocess
import sys

HOME = pathlib.Path("/home/demo")
WORK = HOME / "Git"
REMOTES = HOME / ".remotes"
ORG = "example-org"
NOW = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)


def git(repo, *args, hours=0):
    when = (NOW - dt.timedelta(hours=hours)).strftime("%Y-%m-%dT%H:%M:%SZ")
    env = dict(os.environ, GIT_AUTHOR_DATE=when, GIT_COMMITTER_DATE=when)
    subprocess.run(["git", "-C", str(repo), *args], check=True, env=env,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def commit(repo, subject, hours, name="CHANGES.md"):
    with open(repo / name, "a") as out:
        out.write(f"- {subject}\n")
    git(repo, "add", "-A", hours=hours)
    git(repo, "commit", "-m", subject, hours=hours)


def make(name, host="github.com"):
    repo = WORK / name
    bare = REMOTES / ORG / f"{name}.git"
    bare.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(["git", "init", "-q", "--bare", "-b", "main", str(bare)], check=True)
    repo.mkdir(parents=True)
    git(repo, "init", "-q", "-b", "main")
    (repo / "README.md").write_text(f"# {name}\n")
    (repo / "notes.md").write_text("notes\n")
    commit(repo, "chore: initial commit", 400)
    commit(repo, "docs: describe the settings", 90)
    git(repo, "remote", "add", "origin", f"git@{host}:{ORG}/{name}.git")
    git(repo, "push", "-q", "-u", "origin", "main")
    return repo


def behind(repo, subject, hours):
    """Puts one commit on origin/main that the local main does not have."""
    commit(repo, subject, hours)
    git(repo, "push", "-q", "origin", "main")
    git(repo, "reset", "-q", "--hard", "HEAD~1")


for stale in (HOME / "code", HOME / ".config/arcanum", HOME / ".local", WORK, REMOTES, HOME / ".demo/gh"):
    shutil.rmtree(stale, ignore_errors=True)

(HOME / ".gitconfig").write_text(
    "[user]\n\tname = Demo User\n\temail = demo@example.com\n"
    "[advice]\n\tdetachedHead = false\n"
    f"[core]\n\tsshCommand = {HOME}/bin/demo-ssh\n")

# atlas-api: on a pushed feature branch, with main one commit behind.
atlas = make("atlas-api")
git(atlas, "switch", "-q", "-c", "feature/rate-limit")
commit(atlas, "feat: add rate limiting", 6, "limits.md")
git(atlas, "push", "-q", "-u", "origin", "feature/rate-limit")
git(atlas, "switch", "-q", "main")
behind(atlas, "fix: keep the reading order", 3)
git(atlas, "switch", "-q", "feature/rate-limit")

# billing-service: one commit behind, with two changed files.
billing = make("billing-service")
behind(billing, "fix: round invoice totals", 20)
for changed in ("README.md", "notes.md"):
    with open(billing / changed, "a") as out:
        out.write("draft\n")

# docs-site: one commit behind and nothing else.
behind(make("docs-site"), "docs: add the install page", 30)

# mobile-app: one commit not pushed, and not on GitHub.
mobile = make("mobile-app", "gitlab.example.com")
commit(mobile, "feat: add the offline banner", 2)

# web-client: on a branch that was merged and then deleted on the remote.
web = make("web-client")
git(web, "switch", "-q", "-c", "feature/login")
commit(web, "feat: add the login form", 50, "login.md")
git(web, "push", "-q", "-u", "origin", "feature/login")
git(web, "switch", "-q", "main")
git(web, "merge", "-q", "--no-ff", "-m", "Merge pull request #12 from example-org/feature/login", "feature/login", hours=40)
git(web, "push", "-q", "origin", "main")
git(web, "push", "-q", "origin", "--delete", "feature/login")
git(web, "update-ref", "refs/remotes/origin/feature/login", "feature/login")
git(web, "reset", "-q", "--hard", "HEAD~1")
git(web, "switch", "-q", "feature/login")


def pull_request(repo, branch, number, title, review, checks):
    path = HOME / ".demo/gh" / repo / (branch.replace("/", "_") + ".json")
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps({
        "number": number, "title": title, "state": "OPEN", "isDraft": False, "reviewDecision": review,
        "url": f"https://github.com/{ORG}/{repo}/pull/{number}", "headRefName": branch, "baseRefName": "main",
        "statusCheckRollup": checks, "additions": 120, "deletions": 14,
        "createdAt": (NOW - dt.timedelta(hours=6)).strftime("%Y-%m-%dT%H:%M:%SZ")}))


pull_request("atlas-api", "feature/rate-limit", 42, "feat: add rate limiting", "APPROVED",
             [{"status": "COMPLETED", "conclusion": "SUCCESS"}])
pull_request("web-client", "feature/login", 12, "feat: add the login form", "REVIEW_REQUIRED",
             [{"status": "IN_PROGRESS", "conclusion": ""}])
(HOME / ".demo/gh/latest-release").write_text(sys.argv[1] + "\n")

config = HOME / ".config/arcanum/config.yaml"
config.parent.mkdir(parents=True)
config.write_text(json.dumps({"tls": {"enabled": False}, "refresh_interval": 0, "auto_update": False}))

# A rune and an aspect to install.
hello = HOME / "hello"
(hello / "bin").mkdir(parents=True, exist_ok=True)
(hello / "rune.yaml").write_text(
    "apiVersion: arcanum.dev/v1\nname: hello\nversion: 1.0.0\n"
    'shortDescription: "Say hello to the current repository"\nauthor: demo\ncommand: ./bin/hello\n'
    'examples:\n  - "arc hello"\n')
(hello / "bin/hello").write_text('#!/bin/bash\necho "hello from $PWD"\n')
(hello / "bin/hello").chmod(0o755)
uptime = HOME / "uptime"
uptime.mkdir(exist_ok=True)
(uptime / "aspect.yaml").write_text(
    "apiVersion: arcanum.dev/v1\nname: uptime\nversion: 0.2.0\n"
    'shortDescription: "Show service uptime on each repository"\nauthor: demo\n'
    "type: dashboard-widget\nentrypoint: index.html\n")
(uptime / "index.html").write_text("<p>uptime</p>\n")
PY
}

# record <name> [--setup <shell>] <command>...
# A command is what the page shows; "shown ::: run" runs something else for it.
record() {
  local name=$1 setup="" shown run raw
  shift
  if [ "$1" = --setup ]; then setup=$2; shift 2; fi
  rm -rf "${ROOT:?}/home"
  cp -a "$ROOT/home.start" "$ROOT/home"
  if [ -n "$setup" ]; then inside /bin/bash -c "$setup" >/dev/null 2>&1 || true; fi
  : >"$OUT/$name.html"
  for shown in "$@"; do
    run=${shown#* ::: }
    shown=${shown%% ::: *}
    printf '<span class="cli-prompt">$</span> <span class="cli-command">%s</span>\n' \
      "$(printf '%s' "$shown" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/>/\&gt;/g')" >>"$OUT/$name.html"
    raw=$(inside /usr/bin/env COLORTERM=truecolor script -qec "stty cols $COLUMNS_WIDE; $run" /dev/null </dev/null || true)
    printf '%s\n' "$raw" | python3 "$SCRIPT_DIR/ansi2html.py" >>"$OUT/$name.html"
  done
  echo "recorded $name"
}

bash "$DEMO" build "$ROOT" "$2" >/dev/null
write_fixture
version=$(inside arc --version | sed 's/^arc version \([^ ]*\).*/\1/')
inside /usr/bin/python3 /home/demo/.demo/cli-fixture.py "v$version"
inside arc scan /home/demo/Git >/dev/null
rm -rf "${ROOT:?}/home.start"
cp -a "$ROOT/home" "$ROOT/home.start"
mkdir -p "$OUT"

readonly WORKTREES='cd ~/Git/atlas-api
  git worktree add -q -b fix/typo ~/trees/done main
  git worktree add -q -b spike/cache ~/trees/wip main
  echo draft >~/trees/wip/draft.md
  sed -i "s/^worktree_auto_prune: false/worktree_auto_prune: true/" ~/.config/arcanum/config.yaml'
readonly HTTPS='git -C ~/Git/atlas-api remote set-url origin https://github.com/example-org/atlas-api.git'

record version 'arc --version'
record status 'arc status'
record scan --setup 'rm -rf ~/Git/mobile-app' 'arc scan ~/Git'
record pull 'arc pull --all'
record refresh 'arc refresh'
record sync-all 'arc sync --all'
record sync-dry-run 'arc sync --all --dry-run'
record sync-one --setup "$WORKTREES" 'arc sync atlas-api'
record pr 'arc pr --all'
record amend 'arc amend --all --no-push'
record ssh-dry-run --setup "$HTTPS" 'arc ssh --all --dry-run'
record ssh --setup "$HTTPS" 'arc ssh atlas-api'
record cantrip "arc cantrip add last-commit --run 'git log -1 --format=%s' --scope all" 'arc cantrip run last-commit'
record rune 'arc rune install ./hello' 'arc rune list' \
  'arc hello ::: cd ~/Git/atlas-api && arc hello' 'arc rune update' 'arc rune remove hello --yes'
record aspect 'arc aspect install ./uptime' 'arc aspect list' 'arc aspect disable uptime' 'arc aspect update uptime'
record codex 'arc codex search kube' 'arc codex info golem'
record update 'arc update'
record tls-status 'arc tls status'
record tls-export-ca 'arc tls export-ca'
record completion 'arc completion bash | head -1'
record daemon-foreground 'arc daemon foreground -p 18457 ::: timeout -s INT 4 arc daemon foreground -p 18457'
record daemon-restart 'arc daemon restart'
record daemon-refresh-env 'arc daemon refresh-env'
record daemon-logs --setup 'timeout -s INT 4 arc daemon foreground -p 18457' 'arc daemon logs -n 3'
