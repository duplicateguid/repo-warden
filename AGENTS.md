# Agent guide

Arcanum is one Go binary, `arc`: a CLI, and a server with an embedded React dashboard, for watching and managing every git repository cloned on this machine.
On Linux it runs as a systemd user service at `https://arcanum/`. It keeps its state in files, and has no database.
Users scan it at a glance, so legibility and density come before decoration. [PRODUCT.md](PRODUCT.md) has the design principles.

This file is the one source of instructions for agents; `CLAUDE.md` and `.github/copilot-instructions.md` only point here.

## Commands

Run these from the repository root, after `task setup` has provisioned the toolchain once.

| Command | When |
|---|---|
| `task check-go PKG=./internal/git/...` | After each Go change: vets and tests those packages |
| `task check-ui FILES=src/app/hooks` | After each frontend change: typechecks everything, runs vitest on that path |
| `task generate-types` | After changing a Go type, constant or comment that the dashboard's API types come from; commit the result |
| `task check` | After a change that spans both: the two checks on the whole tree |
| `task build-arcanum` | The gate: it must pass before you open a pull request. CI runs the same build |

- `PKG` and `FILES` are relative to `projects/arcanum`; quote several values together.
- **Never run `task dev` unless the user tells you to.** It stops, reinstalls and restarts the service the user is working with. `task install-arcanum`, `task host-setup` and `task clean-dev-certs` (which uses `sudo` to edit the system trust store) also change the machine: the same rule applies.
- Go tests run with a temporary home directory however you start them, so they leave the real `~/.config/arcanum` alone. `internal/testenv` does this, and replaces `gh`, `copilot`, `claude`, `codex`, `xdg-open`, `open`, `pueue`, `pueued`, `systemctl` and `systemd-run` with stand-ins that fail.
- Cite only these tasks in a pull request's testing section. More: [Build and Test](docs/content/docs/contributing/build-and-test.md), [Troubleshooting](docs/content/docs/contributing/troubleshooting.md).

## Map

Outside the application: `plugins/` (published copies of the bundled plugins), `codex.yaml` (their index), `docs/` (the Hugo site), `scripts/` (what the tasks and CI call).

In `projects/arcanum`, Go:

| Path | What it holds |
|---|---|
| `main.go`, `cmd/` | Entry point; CLI commands (Cobra) |
| `internal/server/` | HTTP and WebSocket handlers (`routes.go` lists the routes); embeds the built dashboard from `dist/` |
| `internal/auth/`, `internal/tls/` | Token, `Host` and `Origin` checks; local certificate authority and certificates |
| `internal/config/` | `config.yaml`: types, defaults, load, save, paths |
| `internal/git/` | Git operations: status, branches, sync, worktrees |
| `internal/github/` | Pull requests, through the `gh` CLI |
| `internal/scanner/`, `internal/refresh/`, `internal/scheduler/` | Finding repositories; fetch and fast-forward; periodic refresh |
| `internal/background/` | Background work that is stopped and waited for together |
| `internal/repolock/` | The one lock per repository, for whatever moves `HEAD` or rewrites a branch |
| `internal/instructions/` | Instruction files that Claude Code and Copilot read; findings about them; setup installs. `proposal/` stores proposed changes and writes the approved ones; `pass/` has an agent without tools propose one |
| `internal/notification/` | Event bus, preferences, digest, stored history |
| `internal/familiar/`, `internal/agentcli/`, `internal/copilotmodels/` | Agent sessions and their worktrees; AI CLI command lines; Copilot's models |
| `internal/plugin/`, `internal/codex/`, `internal/cantrip/` | Installing and running runes and aspects; the registry of bundled plugins; cantrip scripts |
| `internal/security/` | Vulnerability scans and fixes |
| `internal/jobs/` | Background jobs: their records, one file each, safe to write from two processes; `Manager`, the daemon's side, which starts, cancels and watches them; `Runner`, the work, in the process of `arc job run`; the allowlist of dashboard commands |
| `internal/jobs/pueue/` | Arcanum's own pueue instance, which jobs run in: starting it, groups, tasks, status, logs. The only code that knows pueue |
| `internal/rebaseassist/` | The agent run on a rebase that a sync left stopped |
| `internal/syncstate/` | Why a repository cannot be synced, kept on disk until a sync succeeds |
| `internal/terminal/host/` | A terminal that outlives the pages that show it: the last output, and one page at a time on a socket. Jobs of kind `session` hold one |
| `internal/terminal/`, `internal/session/`, `internal/shellenv/` | Browser terminal; saved command output; the shell and environment commands run in |
| `internal/daemon/`, `internal/health/`, `internal/hostsetup/`, `internal/updater/` | systemd service; health probe; host setup report; self-update |
| `internal/platform/` | What `arc` can do on each operating system, taken from `GOOS` |
| `internal/cluster/`, `internal/golemstats/`, `internal/docserver/` | Helm chart lookup; golem run history; a repository's docs server |
| `internal/repolabel/`, `internal/usage/`, `internal/ui/` | Card labels; local usage records; terminal styling |
| `internal/atomicfile/`, `internal/safepath/`, `internal/parallel/` | Crash-safe writes; paths from untrusted names; bounded concurrency |
| `internal/boundedexec/` | Subprocesses that cannot hang their caller; `execguard/` is the test that no file goes round them |
| `internal/sizeguard/` | Test only: the file size limits |
| `internal/tsgen/` | Development only: generates the dashboard's API types; `table.go` lists them |
| `internal/testenv/` | Test only: keeps test runs out of the real home directory |

Frontend, in the same directory:

| Path | What it holds |
|---|---|
| `src/app/views/`, `src/app/shell/` | One view per tab, with its hooks; the frame around them |
| `src/app/components/` | Shared components, with a folder each for the background animation, clusters, familiars, instruction files, notifications, pull requests, security and settings |
| `src/app/api/` | Typed API calls, one file per domain, types in `types/`, most of them re-exported from `generated/`; import from `client.ts` |
| `src/app/skins/` | Skin registry, slots, shared primitives, and the `ledger/` and `tarot/` presenters |
| `src/app/lib/`, `src/app/hooks/`, `src/app/context/` | Helpers, themes and control classes; shared hooks; React contexts |
| `src/styles/` | Global CSS, and one stylesheet or more per skin |
| `src/testing/`, `src/tooling/` | Code that only tests import; code that only the Vite and Vitest configs import |
| `packages/ui/`, `packages/utils/` | `@loom/ui` (Radix components) and `@loom/utils` (`cn()`) |

## Invariants

Where no test is named, nothing stops you breaking the rule: check it yourself.

| Rule | Enforced by |
|---|---|
| Git runs through the `git` binary, never a Git library. New git operations go in `internal/git`, through its `Runner`, which sets a deadline by the kind of command (`command_kind.go`: list a new subcommand that reads or uses the network there). Inside the package call `run`, not the runner, so that a read made of several commands fails when one is stopped. Fetch first, then change files with a command that does not touch the network: a pull can be stopped half-way. Give a reset or checkout `flagNoRecurse`, since git overwrites edits in submodules otherwise. Pass on the caller's context; undo work under `context.WithoutCancel` | No test: the subprocess guard below forbids `os/exec`, not a `git` command built with `boundedexec` elsewhere. Some older code outside `internal/git` runs `git` itself, and `internal/security` has to, since `internal/git` imports it |
| Any other subprocess that a request or a background job waits for is built with `internal/boundedexec`, not `os/exec`, and gets a context that has a deadline: the package sets the `WaitDelay` but no deadline. For `gh`, use `runGH` or `ghCommand` in `internal/github/run.go`, which do the same | `TestNoFileReachesForExecDirectly` in `internal/boundedexec/execguard`, over every Go package; its `repository_test.go` lists the exempt files, those still to be moved over apart. No test checks that callers pass a deadline |
| An agent that works on an instruction file in the background has no tools, and can only answer with a proposal: `internal/instructions/pass`, whose `doc.go` lists the rules A-1 to A-6. Its flags and variables are in `internal/agentcli/toolless.go`; each was tried on the CLIs, so try a change to them too | The `TestA1_` to `TestA6_` tests, with stand-in CLIs: they cannot tell whether a real CLI keeps to its flags |
| Arcanum's own code writes an instruction file only in `internal/instructions/proposal`, through `Store.Apply` and `Store.Undo`, and only when the user asked for it. Its `doc.go` lists the rules W-1 to W-7. A setup install of the playbook runs the playbook's script, which links rules in, outside these rules (ADR 033). What the report may read (`File.Readable()`) says nothing about what may be written | The `TestW1_` to `TestW7_` tests for the rules; no test that nothing else writes |
| A background job keeps to the rules J-1 to J-9 of ADR 035, among them: the environment of a task has names and paths only, every check is made again when the job runs, and a fix never touches the user's checkout or the default branch | The `TestJ1_` to `TestJ9_` tests in `internal/jobs`, `internal/jobs/pueue` and `internal/server`, with a stand-in for pueue |
| Background work of the server starts with `Server.startBG`, never a bare `go`, and ends with the context it is given, so that a stop can cancel it and wait for it. A change that a request makes runs under `changeContext()` | No test |
| Every Go package with tests has `func TestMain(m *testing.M) { testenv.Run(m) }`; one that needs its own set-up calls `testenv.Isolate` in `TestMain` | `TestEveryPackageIsIsolated` in `internal/testenv` |
| Dashboard colours come from theme tokens (`--arc-*`), never literals | `src/app/lib/themeTokenCoverage.test.ts` fails on a token no theme emits and on a hex fallback in `var()`, in TypeScript sources only. Stylesheets and other literal colours are not checked |
| Text and accents stay readable in every theme; build accent buttons and badges with `lib/controls.ts` | `themes.contrast`, `controls.contrast` and `accent-ink.guard` tests in `src/app/lib/`; `src/app/skins/skins.contrast.test.ts` |
| Code outside `src/app/skins/` never compares the active skin's id; use a slot, a primitive or a field of the skin | `src/app/skins/skinIdComparison.guard.test.ts` |
| `plugins/` and `codex.yaml` match `internal/codex/registry/`; change both | `TestPluginsMirrorRegistry`, `TestRootIndexMatchesEmbeddedIndex` |
| Notification rules written in both Go and TypeScript agree | `TestEligibilityRulesMatchTheSharedFixture` and `src/app/lib/notification-types.symmetry.test.ts`, on one shared fixture, for delivery eligibility only. The categories, labels, digest windows and default preferences are generated. The category of an event type (`CategoryOf`, `getCategoryFromType`) has no cross-language test: change both sides by hand |
| API types and notification values in `src/app/api/generated/` come from Go: never edit them, run `task generate-types`. A response is a named struct at package level, listed in `internal/tsgen/table.go`, with `[]` rather than null for an empty list | `TestGeneratedFilesAreCurrent` in `internal/tsgen`, which every fast check runs. No test finds a response that is not listed, or a null list |
| REST calls go through `src/app/api/`. The one exception is `src/app/lib/command-stream.ts`, which streams `/api/command/run` through `fetchWithAuth`; do not add another | `src/app/apiAccess.guard.test.ts` |
| Source files stay under 500 lines, test files under 800: see [Writing code](#writing-code) | `TestSourceFilesStayUnderTheirLimit` in `internal/sizeguard`: Go, TypeScript, CSS, shell and Python in `projects/arcanum`, `docs`, `scripts` and `plugins` |

## Writing code

- **Keep a source file under 500 lines and a test file under 800.** A change that would pass the limit splits the file as well. Split a file that is already over it first, in a commit that only moves code. Split along a responsibility, such as a domain or a layer, not by line count, and split the test file with its subject. Generated files and `testdata` are exempt.
- Unit-test every new or changed function: normal use, edge cases and errors, with at least 85% coverage of new code. Use table-driven tests when several inputs are checked.
- Keep the cognitive complexity of a function under 15: return early, and split it into named helpers instead of nesting.
- Do not repeat a string literal. Name it once, as a constant, a variable or a setting; this includes error messages, keys, URLs and format strings.
- **Tests write only under `t.TempDir()`.** Containerized builds (`LOCAL_BUILD_ARG=`) may run them in a read-only container at `/app/`. Point every path field that defaults to the working directory when empty at the temporary directory too; otherwise the test fails in that container with "permission denied".
- Handle every return value; discard one on purpose with the blank identifier: `_, _ = fmt.Fprintf(...)`.
- A `switch` on a typed constant, `iota` enums above all, has a case for every constant, even if it only holds a comment.
- After `if err == nil` in a test, use `t.Fatal`, or `return` after `t.Error`, so later lines cannot dereference a nil value.
- Update the documentation a change affects (READMEs, `docs/`, godoc) in the same pull request. Every plan has a todo for this and one for tests.
- [Conventions](docs/content/docs/contributing/conventions.md) has the libraries, contrast rules and how to write a guard test; [Adding a skin](docs/content/docs/contributing/adding-a-skin.md) covers skins.

## Pull requests

- Before you open one, tidy the commits into logical groups that each build, with a fix in the commit it corrects, so that the pull request can be rebase-merged.
- The description says what changes and why, and how it was tested. Leave out preambles and disclaimers, and update it when the diff changes.
- Leave merging into `main` to a maintainer, and do not turn on auto-merge there.

## Decision records

They are in `docs/content/docs/adrs/`, one decision per file. Before changing a subject, list that directory, pick the records on it by file name and read them; the table in `overview.md` is only a selection.

Add one when you choose between real alternatives and the choice constrains later work: a dependency, a protocol, a storage format, a security boundary, a cross-cutting pattern. A bug fix or a local refactor needs none. Take the next number and copy the front matter and headings of the latest record. If your change makes an existing record untrue, correct it in the same pull request.

## Branches, versions and parallel work

- Branch from `main`, or from the integration branch you were given, and target the same one. Check which one it is before you compare or open a pull request. Use [Conventional Commits](https://www.conventionalcommits.org/).
- Name a branch that targets `main` `feat/<slug>`, `fix/<slug>` and so on, and a part of a larger change that targets an integration branch `block/<plan>-<id>`: a ruleset with required checks covers `feat/**`.
- Never force-push `main`. On a branch of your own, force-push only with a lease.
- Never discard changes you did not make: restore a file by its name, not the whole working tree, and delete untracked files one by one.
- When a plan has independent tasks, run them as parallel sub-agents.
- **Only the primary agent bumps the version, never a sub-agent**: sub-agents cannot see each other's bumps and would conflict.
- `version.yaml` follows semver, counted from the version on `main`: a feature bumps minor (0.14.1 to 0.15.0), a fix to something on `main` bumps patch (0.14.1 to 0.14.2).
- Bump once per branch, on the first meaningful change. Later fixes on the branch do not bump again, since its version is not released yet. Skip the bump if the user has already changed `version.yaml`.
