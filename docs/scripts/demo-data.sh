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

# The generator runs inside the sandbox, so it cannot write anywhere else.
write_generator() {
  cat >"$1/home/.demo/generate.py" <<'PY'
import datetime as dt
import json
import os
import pathlib
import re
import subprocess

HOME = pathlib.Path("/home/demo")
CODE = HOME / "code"
DATA = HOME / ".demo"
ORG = "example-org"
NOW = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)
ME = ("Demo User", "demo@example.com")
MIRA = ("Mira Holt", "mira@example.com")


def ago(**delta):
    return (NOW - dt.timedelta(**delta)).strftime("%Y-%m-%dT%H:%M:%SZ")


def write(path, content):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content if isinstance(content, str) else json.dumps(content))


def git(repo, *args, hours=None, author=ME):
    env = dict(os.environ)
    if hours is not None:
        when = ago(hours=hours)
        for role in ("AUTHOR", "COMMITTER"):
            env |= {f"GIT_{role}_DATE": when, f"GIT_{role}_NAME": author[0], f"GIT_{role}_EMAIL": author[1]}
    subprocess.run(["git", "-C", str(repo), *args], check=True, env=env, stdout=subprocess.DEVNULL)


def commit(repo, subject, hours, author=ME, name="CHANGES.md"):
    with open(repo / name, "a") as out:
        out.write(f"- {subject}\n")
    git(repo, "add", "-A")
    git(repo, "commit", "-m", subject, hours=hours, author=author)


# ── Repositories ────────────────────────────────────────────────────────────

GO = {"go.mod": "module example.org/demo\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() {}\n"}
NODE = {"package.json": '{"name": "demo", "private": true}\n'}
PYTHON = {"pyproject.toml": '[project]\nname = "demo"\nversion = "0.1.0"\n'}


def golem(major, minor, patch):
    return {"version.yaml": f"major: {major}\nminor: {minor}\npatch: {patch}\n"}


def chart(name, version):
    return {f"helm-charts/{name}/Chart.yaml": f"apiVersion: v2\nname: {name}\nversion: {version}\n"}


HUGO = {"docs/hugo.toml": 'title = "Moss"\n'}
DOCKER = {"Dockerfile": "FROM scratch\n"}

# name: files, commits ahead, commits behind, uncommitted files, hours since the last commit, card label
REPOS = {
    "lantern-service": (GO | DOCKER | golem(2, 4, 1) | chart("lantern-service", "2.4.1"), 2, 0, 0, 3, "Keeper of the lights"),
    "paper-kite": (NODE | golem(1, 12, 0) | chart("paper-kite", "1.12.0"), 0, 4, 0, 20, "Letters on the wind"),
    "tidepool": (GO | golem(0, 9, 3) | chart("tidepool", "0.9.3"), 0, 0, 5, 7, None),
    "ember-cli": (GO, 3, 0, 0, 1, None),
    "harbor-charts": (chart("harbor-gateway", "3.1.0"), 0, 0, 0, 70, None),
    "juniper-ui": (NODE | golem(3, 0, 2), 0, 2, 0, 26, "The painted face"),
    "moss-docs": (NODE | HUGO, 0, 0, 0, 50, None),
    "quill-notes": (PYTHON, 1, 3, 0, 32, None),
    "saffron-api": (PYTHON | DOCKER | golem(1, 3, 5), 0, 0, 2, 5, "Spice merchant"),
    "clockwork": (GO, 0, 6, 0, 400, None),
}
PINNED = ("lantern-service", "paper-kite", "tidepool", "ember-cli", "juniper-ui")
FROZEN = ("clockwork", "harbor-charts")
SUBJECTS = ("feat: add the export route", "fix: keep the reading order", "docs: describe the settings",
            "chore: update dependencies", "test: cover the empty state", "refactor: split the parser")


def make_repo(name, spec):
    files, ahead, behind, dirty, hours, _ = spec
    repo = CODE / name
    repo.mkdir(parents=True)
    git(repo, "init", "-q", "-b", "main")
    write(repo / "README.md", f"# {name}\n")
    write(repo / ".gitignore", ".claude/\n")
    for path, content in files.items():
        write(repo / path, content)
    commit(repo, "feat: first light", hours + 900)
    for i, subject in enumerate(SUBJECTS[:3]):
        commit(repo, subject, hours + 60 - i * 20, MIRA if i == 1 else ME)
    git(repo, "remote", "add", "origin", f"git@github.com:{ORG}/{name}.git")
    for i in range(behind):
        commit(repo, SUBJECTS[i % len(SUBJECTS)], max(hours - 1 - i, 0) + 1, MIRA)
    publish(repo, "main")
    git(repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
    if behind:
        git(repo, "reset", "-q", "--hard", f"HEAD~{behind}")
    for i in range(ahead):
        commit(repo, SUBJECTS[(i + 3) % len(SUBJECTS)], hours + ahead - 1 - i)
    for i in range(dirty):
        write(repo / f"notes-{i + 1}.md", "draft\n")
    fetched = (NOW - dt.timedelta(minutes=12 + len(name))).timestamp()
    (repo / ".git/FETCH_HEAD").touch()
    os.utime(repo / ".git/FETCH_HEAD", (fetched, fetched))


def publish(repo, branch):
    """Makes branch look pushed: there is no remote to push to."""
    git(repo, "update-ref", f"refs/remotes/origin/{branch}", branch)
    track(repo, branch)


def track(repo, branch):
    git(repo, "config", f"branch.{branch}.remote", "origin")
    git(repo, "config", f"branch.{branch}.merge", f"refs/heads/{branch}")


# ── Worktrees ───────────────────────────────────────────────────────────────

def worktree(repo_name, folder, branch, subjects=(), hours=2, pushed=0, dirty=0, state=None):
    """pushed is how many of the commits are on the remote."""
    repo = CODE / repo_name
    path = repo / ".claude/worktrees" / folder
    git(repo, "worktree", "add", "-q", "--no-track", "-b", branch, str(path), "origin/main")
    for i, subject in enumerate(subjects):
        commit(path, subject, hours + len(subjects) - 1 - i, name=f"{folder}.md")
        if i + 1 == pushed:
            publish(path, branch)
    if state == "landed":
        publish(path, branch)
    if state == "orphaned":
        track(path, branch)
    for i in range(dirty):
        write(path / f"draft-{i + 1}.md", "draft\n")


def make_worktrees():
    worktree("lantern-service", "theme-picker", "feat/theme-picker",
             ("feat: add the theme picker", "feat: preview a theme on hover", "test: cover the theme picker"), 1, 3)
    worktree("lantern-service", "agent-7c1e", "feat/theme-contrast", ("feat: check the contrast of a theme",), 1, 0, 2)
    worktree("lantern-service", "agent-a90b", "docs/theme-guide", ("docs: explain how to write a theme",), 2, 1)
    worktree("lantern-service", "tidy-changelog", "chore/tidy-changelog", ("chore: sort the changelog entries",), 28, 1)
    worktree("lantern-service", "retry-policy", "fix/retry-policy", (), 0, state="landed")
    worktree("paper-kite", "export-endpoint", "feat/export-endpoint",
             ("feat: stream the export", "fix: close the export file"), 2, 1, 3)
    worktree("paper-kite", "offline-cache", "spike/offline-cache",
             ("feat: sketch an offline cache", "feat: expire cached pages"), 340, 0, 4)
    worktree("tidepool", "tide-tables", "feat/tide-tables", ("feat: read tide tables",), 5, 1)
    worktree("juniper-ui", "button-states", "fix/button-states", ("fix: show the focus ring",), 60, 0)
    worktree("saffron-api", "old-pagination", "feat/old-pagination", ("feat: page by cursor",), 220, 1, state="orphaned")
    git(CODE / "saffron-api", "update-ref", "-d", "refs/remotes/origin/feat/old-pagination")


# ── Agent sessions ──────────────────────────────────────────────────────────

def session_id(n):
    return f"00000000-0000-4000-8000-{n:012d}"


# number, name, folder, status, minutes in that status, entrypoint, number of the session that started it
SESSIONS = (
    (1, "Ship the theme picker", "lantern-service", "busy", 4, "claude-desktop", None),
    (2, "Choose a default theme", "lantern-service/.claude/worktrees/theme-picker", "waiting", 9, "claude-desktop", 1),
    (3, "Check theme contrast", "lantern-service/.claude/worktrees/agent-7c1e", "busy", 2, "claude-desktop", 1),
    (4, "Add the export endpoint", "paper-kite/.claude/worktrees/export-endpoint", "busy", 16, "cli", None),
    (5, "Read tide tables", "tidepool/.claude/worktrees/tide-tables", "idle", 95, "cli", None),
    (6, "Tidy the changelog", "lantern-service/.claude/worktrees/tidy-changelog", "idle", 320, "claude-desktop", None),
)


def make_sessions():
    """Session files without a pid; serve.sh adds one and starts the process."""
    records = HOME / ".config/Claude/claude-code-sessions/demo-account/demo-org"
    for n, name, folder, status, minutes, entrypoint, parent in SESSIONS:
        millis = int((NOW - dt.timedelta(minutes=minutes)).timestamp() * 1000)
        started = int((NOW - dt.timedelta(minutes=minutes + 70)).timestamp() * 1000)
        entry = {"pid": 0, "sessionId": session_id(n), "name": name, "cwd": str(CODE / folder), "status": status,
                 "statusUpdatedAt": millis, "startedAt": started, "entrypoint": entrypoint}
        if status == "waiting":
            entry["waitingFor"] = "permission to run a command"
        if entrypoint == "claude-desktop":
            entry["hostSessionId"] = f"local_demo-{n}"
            record = {"cliSessionId": session_id(n), "title": name}
            if parent:
                record["spawnedFrom"] = {"sessionId": f"local_demo-{parent}"}
            write(records / f"local_demo-{n}.json", record)
        write(DATA / f"sessions/{n}.json", entry)
    # The worktree of a finished subagent, which still names the session that started it.
    write(HOME / f".claude/projects/demo/{session_id(1)}/subagents/agent-a90b.meta.json", {})


# ── Pull requests ───────────────────────────────────────────────────────────

# role, repo, number, title, branch, author, checks, review, draft, +, -, hours old, labels, body
PRS = (
    ("review-requested", "juniper-ui", 88, "Rework the empty states", "feat/empty-states", "mira-holt", "SUCCESS",
     "REVIEW_REQUIRED", False, 214, 63, 5, ["design"], "Every list now says what belongs in it and offers the first step."),
    ("review-requested", "paper-kite", 141, "Deliver letters in batches", "feat/batch-delivery", "tobias-renn", None,
     "REVIEW_REQUIRED", False, 402, 118, 22, ["enhancement"], "Groups outgoing letters so that a burst no longer opens one connection each."),
    ("review-requested", "saffron-api", 57, "Bump the http client from 4.1.0 to 4.2.0", "dependabot/pip/http-client-4.2.0",
     "dependabot", "SUCCESS", "REVIEW_REQUIRED", False, 6, 6, 30, ["dependencies"], "Bumps the http client from 4.1.0 to 4.2.0."),
    ("review-requested", "tidepool", 33, "Bump the test runner from 2.0.4 to 2.1.0", "dependabot/go_modules/test-runner-2.1.0",
     "dependabot", "FAILURE", "REVIEW_REQUIRED", False, 4, 4, 52, ["dependencies"], "Bumps the test runner from 2.0.4 to 2.1.0."),
    ("assignee", "harbor-charts", 19, "Set resource limits on the gateway", "fix/gateway-limits", "mira-holt", "SUCCESS",
     "CHANGES_REQUESTED", False, 38, 9, 76, ["bug"], "The gateway had no memory limit and could starve its node."),
    ("author", "lantern-service", 212, "Add a theme picker", "feat/theme-picker", "demo", "SUCCESS",
     "APPROVED", False, 326, 41, 3, ["enhancement"], "Pick a theme from a grid of previews. The choice is kept per device."),
    ("author", "lantern-service", 209, "Tidy the changelog", "chore/tidy-changelog", "demo", None,
     "", True, 57, 80, 28, ["documentation"], "Sorts the entries and links each release."),
    ("author", "paper-kite", 139, "Stream the export", "feat/export-endpoint", "demo", "FAILURE",
     "REVIEW_REQUIRED", False, 188, 22, 26, ["enhancement"], "Writes the export row by row instead of holding it in memory."),
    ("author", "tidepool", 31, "Read tide tables", "feat/tide-tables", "demo", "SUCCESS",
     "REVIEW_REQUIRED", False, 143, 12, 7, [], "Parses the published tables and caches a week of them."),
)


def make_pull_requests():
    found = {"review-requested": [], "assignee": [], "author": []}
    for role, repo, number, title, branch, author, checks, review, draft, plus, minus, hours, labels, body in PRS:
        check = {"status": "COMPLETED" if checks else "IN_PROGRESS", "conclusion": checks or ""}
        pr = {"number": number, "title": title, "state": "OPEN", "url": f"https://github.com/{ORG}/{repo}/pull/{number}",
              "reviewDecision": review, "headRefName": branch, "isDraft": draft, "createdAt": ago(hours=hours),
              "additions": plus, "deletions": minus, "baseRefName": "main"}
        write(DATA / "gh" / repo / f"{branch.replace('/', '_')}.json", pr | {"statusCheckRollup": [check]})
        found[role].append(pr | {
            "bodyText": body, "repository": {"nameWithOwner": f"{ORG}/{repo}"}, "author": {"login": author},
            "labels": {"nodes": [{"name": label} for label in labels]},
            "commits": {"nodes": [{"commit": {"statusCheckRollup": {"contexts": {"nodes": [check]}}}}]}})
    for role, nodes in found.items():
        write(DATA / f"gh/search-{role}.json", {"data": {"search": {"nodes": nodes}}})


# ── Golem stats and achievements ────────────────────────────────────────────

# id: tier reached (or None), progress to the next, detail, days since earned
EARNED = {
    "ten-in-a-row": ("silver", 0.62, "best 31", 6), "quick-fix": (None, 1, "fastest 1m 12s", 19),
    "golem-keeper": ("bronze", 0.44, "220", 11), "under-a-minute": (None, 1, "typical 48s", 24),
    "night-owl": (None, 1, "", 33), "full-house": (None, 1, "best 3 of 3", 15), "up-to-date": (None, 1, "on 1.18.0", 2),
    "clean-sweep": (None, 1, "latest scan clear", 4), "diet": (None, 1, "29%", 41), "exterminator": ("bronze", 0.37, "37", 9),
    "comeback": (None, 1, "a pass after 6 failures", 28),
}
PROGRESS = {
    "spring-cleaning": (0.55, "14%"), "first-try": (0.7, "best 7"), "flake-hunter": (0.36, "best 18"), "early-bird": (0, ""),
    "daily-driver": (0.4, "best 12"), "clean-streak": (0.63, "best 19"), "patch-tuesday": (0.2, "fastest 71h 00m"),
    "zero-day-zero": (0.6, "best 3"), "watchful": (0.5, "best 15"), "fully-covered": (0.67, "best 2 of 3 images"),
    "fresh-eyes": (0.45, "best 9"),
}


# Fill, edge and glyph colours of a badge, and its number of tier dots, as golem's stats plugin draws them.
METALS = {"bronze": ("#CF8250", "#8A4B22", "#331704", 1), "silver": ("#CBD1DE", "#7A839A", "#262B3A", 2),
          "gold": ("#FFC94D", "#B07A08", "#453000", 3), None: ("none", "#7F859B", "#7F859B", 0)}


def draw_badge(icon, metal, tiered):
    """Redraws a fixture badge in the metal of the tier it has here."""
    fill, edge, glyph, dots = METALS[metal]
    icon = re.sub(r"<circle [^>]*r=\"1.9\"[^>]*/>", "", icon)
    icon = re.sub(r'fill="[^"]*" stroke="[^"]*" stroke-width="3"', f'fill="{fill}" stroke="{edge}" stroke-width="3"', icon)
    icon = re.sub(r'fill="none" stroke="[^"]*" stroke-width="2"', f'fill="none" stroke="{glyph}" stroke-width="2"', icon)
    marks = "".join(f'<circle cx="{32 + (i - (dots - 1) / 2) * 6}" cy="51" r="1.9" fill="{glyph}"/>' for i in range(dots))
    return icon.replace("</svg>", marks + "</svg>") if tiered else icon


def make_golem_stats():
    base = json.loads((DATA / "stats-fixture.json").read_text())
    for badge in base["achievements"]:
        if badge["id"] in EARNED:
            tier, progress, now, days = EARNED[badge["id"]]
            badge |= {"earned": True, "progress": progress, "now": now, "earned_at": ago(days=days)}
            badge["tier"] = tier or ""
            badge["icon"] = draw_badge(badge["icon"], tier or "gold", tier is not None)
        else:
            badge["icon"] = draw_badge(badge["icon"], None, False)
            progress, now = PROGRESS.get(badge["id"], (0, ""))
            badge |= {"earned": False, "progress": progress, "now": now, "tier": ""}
    runs = base["runs"]
    seconds = (61, 58, 74, 52, 49, 55, 47, 66, 48, 45, 51, 44)
    runs |= {"runs": 64, "passed": 60, "failed": 4, "stopped": 0, "seconds": 3420, "typical": 48}
    runs["latest"] = [{"at": ago(hours=(len(seconds) - i) * 9), "seconds": s, "result": "failed" if i in (2, 7) else "passed"}
                      for i, s in enumerate(seconds)]
    for name, spec in REPOS.items():
        if "version.yaml" in spec[0]:
            write(DATA / f"gol/{name}.json", base | {"repo": f"github.com/{ORG}/{name}"})


# ── Cluster ─────────────────────────────────────────────────────────────────

CONTEXT = "demo-harbor"
# release, namespace, chart, deployed version, revision, status, hours since the deploy
RELEASES = (
    ("lantern-service", "apps", "lantern-service", "2.4.0", 18, "deployed", 40),
    ("paper-kite", "apps", "paper-kite", "1.12.0", 31, "deployed", 1),
    ("tidepool", "apps", "tidepool", "0.9.3", 7, "deployed", 2),
    ("harbor-gateway", "ingress", "harbor-gateway", "3.1.0", 12, "deployed", 96),
    ("metrics-stack", "monitoring", "metrics-stack", "61.2.0", 4, "deployed", 300),
)
NODES = (("harbor-1", "820m", 41, "6120Mi", 52), ("harbor-2", "1310m", 66, "8904Mi", 74), ("harbor-3", "540m", 27, "4410Mi", 37))


def pod(name, namespace, node, phase="Running", ready=True, restarts=0, reason=None, hours=40):
    state = {"waiting": {"reason": reason}} if reason else {"running": {"startedAt": ago(hours=hours)}}
    return {"metadata": {"name": name, "namespace": namespace, "creationTimestamp": ago(hours=hours)},
            "spec": {"nodeName": node, "containers": [{"image": f"registry.example.org/{name.rsplit('-', 2)[0]}:latest"}]},
            "status": {"phase": phase, "containerStatuses": [
                {"name": "main", "ready": ready, "restartCount": restarts, "state": state}]}}


def make_cluster():
    write(HOME / ".config/golem/config.yaml", f"active-cluster: harbor\nclusters:\n  harbor:\n    kube-context: {CONTEXT}\n"
          "    registries: [registry.example.org/harbor]\n  workshop:\n    kube-context: demo-workshop\n"
          "    registries: [registry.example.org/workshop]\n")
    write(DATA / "gol/cluster.json", {"state": "aligned", "current_context": CONTEXT, "expected_context": CONTEXT, "remedy": ""})
    write(DATA / "kube/get-nodes", {"items": [{"metadata": {"name": n[0]}, "status": {
        "conditions": [{"type": "Ready", "status": "True"}]}} for n in NODES]})
    write(DATA / "kube/top-nodes", "".join(f"{n} {cpu} {cp}% {mem} {mp}%\n" for n, cpu, cp, mem, mp in NODES))
    pods = [pod(f"{release[0]}-6d4f9c7b8-{i}xk2p", release[1], NODES[(i + j) % 3][0], hours=release[6])
            for j, release in enumerate(RELEASES) for i in range(4)]
    pods.append(pod("paper-kite-worker-5b7d8f6c4-q9z7m", "apps", "harbor-2", "Pending", ready=False,
                    reason="ImagePullBackOff", hours=1))
    write(DATA / "kube/get-pods", {"items": pods})
    events = (("BackOff", "Pod", "paper-kite-worker-5b7d8f6c4-q9z7m", "Back-off pulling image paper-kite-worker:latest", 14, 4),
              ("Unhealthy", "Pod", "tidepool-6d4f9c7b8-1xk2p", "Readiness probe failed: connection refused", 3, 50))
    write(DATA / "kube/get-events", {"items": [
        {"type": "Warning", "reason": reason, "message": message, "count": count, "firstTimestamp": ago(minutes=minutes + 60),
         "lastTimestamp": ago(minutes=minutes), "involvedObject": {"kind": kind, "name": name, "namespace": "apps"}}
        for reason, kind, name, message, count, minutes in reversed(events)]})
    write(DATA / "kube/helm-list", [
        {"name": name, "namespace": namespace, "revision": str(revision), "status": status, "chart": f"{chart_name}-{version}",
         "app_version": version, "updated": (NOW - dt.timedelta(hours=hours)).strftime("%Y-%m-%d %H:%M:%S.000000000 +0000 UTC")}
        for name, namespace, chart_name, version, revision, status, hours in RELEASES])


# ── Usage stats, configuration, shell ───────────────────────────────────────

FEATURES = (("Repositories view", 148, 0), ("Familiars view", 96, 1), ("Repository details", 83, 2), ("Pull Requests view", 71, 3),
            ("Cantrip palette opened", 44, 5), ("Repo action: pull", 39, 7), ("Clusters view", 21, 22), ("Codex view", 12, 47),
            ("Settings view", 11, 26), ("Achievements view", 9, 50), ("Docs server started", 5, 75))
CANTRIPS = (("prune-stale", 24, 0, 1240, 4), ("golem-build", 19, 2, 47800, 6), ("fleet-dirty", 15, 0, 860, 20),
            ("golem-validate", 9, 1, 21300, 28), ("open-remote", 8, 0, 95, 31))
ERRORS = (("cantrip", "golem-build: exit status 1", 2, 30), ("sync", "quill-notes: main has diverged from origin/main", 4, 9))
ACTIONS = (14, 22, 31, 9, 6, 27, 35, 41, 30, 26, 12, 8, 38, 33)


def make_usage():
    write(HOME / ".config/arcanum/stats.json", {
        "since": ago(days=45),
        "features": {name: {"count": count, "last": ago(hours=hours)} for name, count, hours in FEATURES},
        "cantrips": {name: {"runs": runs, "failed": failed, "last": ago(hours=hours), "durationsMs": [millis]}
                     for name, runs, failed, millis, hours in CANTRIPS},
        "errors": {f"{source}\0{message}": {"source": source, "message": message, "count": count, "last": ago(hours=hours)}
                   for source, message, count, hours in ERRORS},
        "days": {(NOW - dt.timedelta(days=len(ACTIONS) - 1 - i)).strftime("%Y-%m-%d"): n for i, n in enumerate(ACTIONS)}})


def repo_id(name):
    return str(CODE / name).lstrip("/").replace("/", "-")


def make_config():
    # JSON is YAML, so no YAML library is needed. The port is given to `serve`.
    write(HOME / ".config/arcanum/config.yaml", {
        "tls": {"enabled": False}, "refresh_interval": 0, "auto_update": False, "zellij_reap_interval_minutes": -1,
        "terminal_emulator": "kitty", "scan_roots": [str(CODE)],
        "pinned_repos": [repo_id(name) for name in PINNED], "auto_sync_excluded_repos": [repo_id(name) for name in FROZEN],
        "repo_labels": {str(CODE / name): {"custom": spec[5]} for name, spec in REPOS.items() if spec[5]}})


def enable_clusters():
    # The daemon adds the other aspects itself and leaves an existing manifest alone.
    manifest = (DATA / "clusters-aspect.yaml").read_text().replace("enabled: false", "enabled: true")
    write(HOME / ".config/arcanum/aspects/clusters/aspect.yaml", manifest)


def make_shell():
    write(HOME / ".bash_profile", "PS1='\\[\\e[33m\\]\\w\\[\\e[0m\\] \\$ '\n")


write(HOME / ".gitconfig", f"[user]\n\tname = {ME[0]}\n\temail = {ME[1]}\n[advice]\n\tdetachedHead = false\n"
      # A fetch or push from the demo dashboard fails at once instead of leaving the machine.
      "[core]\n\tsshCommand = /usr/bin/false\n")
make_config()
for repo_name, repo_spec in REPOS.items():
    make_repo(repo_name, repo_spec)
make_worktrees()
make_sessions()
make_pull_requests()
make_golem_stats()
make_cluster()
make_usage()
enable_clusters()
make_shell()
PY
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
  for input in "$STATS_FIXTURE" "$CLUSTERS_ASPECT"; do
    [ -f "$input" ] || die "missing $input"
  done
  prepare_root "$root"
  mkdir -p "$root/home/.demo"
  cp "$arc" "$root/home/bin/arc"
  cp "$STATS_FIXTURE" "$root/home/.demo/stats-fixture.json"
  cp "$CLUSTERS_ASPECT" "$root/home/.demo/clusters-aspect.yaml"
  write_stubs "$root"
  write_generator "$root"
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
