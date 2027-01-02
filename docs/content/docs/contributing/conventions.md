+++
title = "Conventions"
description = "Code, test, commit and pull request rules."
icon = "rule"
draft = false
toc = true
weight = 550
tags = ["contributing"]
+++

## Go

- **No external git library** — We shell out to the `git` binary via `os/exec` for reliability and to match what the user has installed.
- **Subprocesses go through `internal/boundedexec`**, never `os/exec` directly, so that a program that hangs cannot hang its caller. Pass a context that has a deadline. For git, use the `Runner` in `internal/git`, which sets one by the kind of command: add a new subcommand that only reads, or that talks to a remote, to the tables in `command_kind.go`, and one that changes files but never asks for a passphrase to `promptless`. Read output line by line with its `LineWriter`, not a pipe, add `KillGroup` unless the command may ask the user something at a terminal (`HasTerminal`), and do not read a command that was stopped (`Interrupted`) as one that answered "no". `TestNoFileReachesForExecDirectly` in `internal/boundedexec/execguard` fails any file outside `internal/boundedexec` that makes a command with `os/exec`. Its `repository_test.go` lists the exempt files with their reasons: those that must not be bounded, and those still to be moved over. [ADR 019](../../adrs/019-bounded-subprocesses/) has the reasons.
- **Cobra** for CLI commands — Each command is a separate file in `cmd/`.
- **Chi** for HTTP routing — Lightweight, stdlib-compatible.
- **Lipgloss** for terminal styling — Tokyo Night color palette defined in `internal/ui/theme.go`.
- Keep packages small and focused. Each `internal/` package has a single responsibility.

## Functions and literals

- Keep the cognitive complexity of a function under 15: return early, and split it into named helpers instead of nesting.
- Do not repeat a string literal. Name it once, as a constant, a variable or a setting; this includes error messages, keys, URLs and format strings.

## File size

Source files stay under 500 lines and test files under 800, so split a longer one along a responsibility, in a commit that only moves code, and its test file with it. `TestSourceFilesStayUnderTheirLimit` in `internal/sizeguard` checks Go, TypeScript, CSS, shell and Python in `projects/arcanum`, `docs`, `scripts` and `plugins`. Files with a `Code generated` line near the top and `testdata` are exempt; any other exception needs an entry with its reason in the test's `allowed` map, and an entry that is no longer needed fails.

## Comments

- **A comment states what the code cannot**: a constraint, or a reason that is not obvious, in a few lines. Name the test that guards it, if there is one.
- **History goes in the commit message**, or in a [decision record](../../adrs/) when it explains a choice that still holds. Do not write how a fault was found, what the code did before, or which attempts failed.
- Keep measured numbers out unless the reader needs them to change the code; the test that measures them stays right when they move.
- A package comment says what the package is for and names its entry points.

## Frontend

- **React 19** with TypeScript
- **Tailwind CSS 4** for styling; colours come from the selected theme (`src/app/lib/themes.ts`) as `--arc-*` CSS variables
- **@loom/ui** — shared component library (Radix primitives), imported as `@loom/ui/button`
- **@loom/utils** — shared utilities (`cn()` helper)
- **Sonner** for toast notifications
- API client in `src/app/api/` — all fetch calls go through typed functions, one file per domain with its types in `types/<domain>.ts`; import them from `client.ts`, which re-exports them all. `src/app/apiAccess.guard.test.ts` fails a call of `fetch` or `fetchWithAuth` anywhere else in `src/app`, apart from the files it names
- **API types are generated from Go**, comments included, into `src/app/api/generated/`: never edit those files. After changing a Go type, constant or comment that they come from, run `task generate-types` and commit the result; a Go test fails until then. For a new response, declare a named struct at package level (not inside the handler, and not a `map[string]any`), add it to `typeFiles` in `internal/tsgen/table.go`, and re-export it from `types/<domain>.ts`. Give a field with a fixed set of values a string type with constants, which becomes a union, and use the `ts` struct tag for what the Go type cannot say. [ADR 024](../../adrs/024-api-types-generated-from-go/) has the rules and what stays written by hand.
- UI components live in `packages/ui/src/` and are consumed via pnpm workspace protocol

## Colour and contrast

Tests enforce these across every theme:

- Text uses the `--arc-text-*` colours, each of which holds 4.5:1 on every surface. Tell tiers apart by size, weight or spacing as well as colour.
- `--arc-accent-*` colours are for borders, dots, icons and focus, which need only 3:1. Do not paint text with an accent on a tint of itself or on `--arc-bg-hover`.
- Build accent buttons and badges with `accentAction` and `accentBadge` from `src/app/lib/controls.ts`.
- Focus rings use the `--ring` token.

## Tests

- **Test every new or changed function**: normal use, edge cases and errors, with at least 85% coverage of new code.
- **Every Go test package isolates itself** from the real home directory, so tests never touch the running daemon's files. A new package needs `func TestMain(m *testing.M) { testenv.Run(m) }` (from `internal/testenv`); a guard test fails without it. Inside tests, `gh`, `copilot`, `claude`, `codex`, `pueue`, `pueued`, `systemctl` and `systemd-run` are stand-ins that fail.
- **A frontend test that needs no DOM starts with `// @vitest-environment node`.** jsdom is the default and costs time to set up for each file; leave it in place for anything that renders, or that reads `window`, `document` or web storage.
- **Table-driven / parameterised tests** for anything validating multiple inputs, rather than duplicated test bodies.
- **Keep the suite fast.** Call `t.Parallel()` in a test that changes nothing the process shares (environment, package variables, standard output). Do not sleep a fixed time to let something happen: wait for it, for instance on a channel or a call that returns once it has, and shorten a deadline that a test has to sit out. In `internal/git`, a parallel test that needs its own `Runner` uses `routeRunner`, not `useRunner`, and one that writes to git's global config calls `isolateGitEnv` and stays serial.
- **Make a new guard fail before you trust it.** Change the thing it protects, watch the named test go red, then revert. A guard that has never been observed failing has not been shown to guard anything, and this is much cheaper to do when you write it than to discover later.

  When doing this, copy the file aside and `diff` it after applying the change, to prove the edit actually landed. An edit that silently matches nothing is indistinguishable from a genuine coverage gap, and it will send you off writing a test for a hole that does not exist. Don't revert with `git checkout <file>` — on a tracked file that discards your *implementation* rather than the experiment, and on an untracked file it does nothing at all.

- **Assert on totals, not on the presence of a token.** `expect(cls).toContain('px-2')` still passes after someone appends `px-4`, which is exactly the edit that breaks a width budget. Parse the values and assert the sum.
- **Read every channel a value can arrive through.** A guard that inspects `className` will not see an equivalent cost written as an inline style. Sum the channels rather than preferring one — what matters is the total, not the syntax that expressed it.
- **jsdom computes no layout.** Every width in it is `0`, so a test comparing two measured values can pass by comparing nothing. Where a real box model is the point, stub `getBoundingClientRect` with concrete numbers, or measure in a browser.
- **Delete coverage whose subject is gone.** A test whose subject no longer exists cannot fail, and reads as protection while providing none. When removing a module, check each referencing test for whether it tests the dead thing or merely *through* it — the second kind is live coverage that happens to sit next to dead coverage, and deleting it wholesale loses real guards.

  Grepping for importers only finds coupling **by name**. Tests can be coupled to a subject **by value** — contrast suites that import only colour tokens, snapshots, fixtures keyed on string ids, anything asserting against a DOM query — and those have no edge in the import graph at all, so a careful reading of it will not surface them. For a token-only test the question is "what element renders this pair, and does it still exist?", which is a search of the render tree instead.

  That list is the set we have hit, not the set that exists; add to it when you find a sixth. It was assembled by applying the rule above twice from different vantage points, and the second application found a gap the first could not see — nothing in the rule's own logic surfaces its limits, so treat the categories as evidence rather than as a specification.

  When such a test is orphaned, delete it rather than repointing it at some other element that happens to use the same values. A green test guarding a pair nobody chose to guard is the assertion's subject invented to justify its survival.

## Documentation

The site's look, layouts and shortcodes come from the [arcane-docs](https://github.com/duplicateguid/arcane-docs) theme; change them there. `docs/` holds only the pages, their images and the settings in `hugo.toml`. Preview the site from the repository root with:

```bash
mise exec -- hugo server --source docs
```

Hugo adds a `require` line for the theme to `docs/go.mod` when it builds. Leave that line out of commits, so that every deployment takes the theme's newest release.

Command output on the [CLI Reference](../../cli-reference/) pages is recorded from a real run, in colour, and included with the `cli` shortcode (`{{</* cli "status" */>}}`). After changing what a command prints, record it again with a locally built `arc`:

```bash
docs/scripts/cli-output.sh /tmp/arc-cli-demo artifacts/projects/arcanum/arc
```

The script runs every command in a sandbox on made-up repositories and rewrites `docs/assets/cli/`. To add an example, add a `record` line at the end of the script. It needs Linux with `bwrap`, `git`, `python3` and `script`.

## Commits

Follow [Conventional Commits](https://www.conventionalcommits.org/):

```
feat: add repo grouping support
fix: handle repos with detached HEAD
docs: update CLI reference for pull command
refactor: extract status badge into shared component
```

## Submitting Changes

1. Create a feature branch from `main`
2. Make focused commits
3. Update the documentation that the change affects
4. Ensure `task build-arcanum` succeeds
5. Tidy the commits into logical groups that each build, with a fix in the commit it corrects, so that the pull request can be rebase-merged
6. Open a pull request that says what changes and why, and how it was tested. Update the description when the diff changes
7. Address review feedback. A maintainer merges

## Reporting Issues

When filing a bug, please include:

- Output of `arc --version`
- Operating system and Go version (`go version`)
- Steps to reproduce
- Expected vs. actual behavior
- Relevant terminal output or screenshots
