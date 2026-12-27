+++
title = "Troubleshooting"
description = "Fixes for common toolchain problems."
icon = "troubleshoot"
draft = false
toc = true
weight = 530
tags = ["contributing", "build", "mise"]
+++

The toolchain is mise-managed to keep builds reproducible across machines and
CI. Most environment problems come from a *previous* Node/npm setup conflicting
with mise. Run **`task doctor`** first — it detects each issue below
(read-only) and prints the exact fix. `task setup` also runs these checks
quietly and nudges you to `task doctor` if it finds something.

## `pnpm install` hangs forever (no output, CPU idle)

After a **pnpm or Node major upgrade**, a `node_modules` tree created by the old
pnpm can deadlock the new pnpm's worker threads, so `pnpm install` hangs with no
output. This only affects existing checkouts (a fresh clone is fine). Fix:

```bash
task reset-frontend          # wipes workspace node_modules and reinstalls
```

## `pnpm` / `node` "command not found" in a script or CI

Non-interactive shells don't run mise's shell activation, so the shims aren't on
`PATH`. Prefix build and local development commands with `mise exec --` or
activate mise first:

```bash
eval "$(mise activate bash)"
```

## A system / nvm Node shadows mise's Node

If you previously installed Node via `apt` or [nvm](https://github.com/nvm-sh/nvm),
that binary can take precedence over mise's in non-activated shells (and nvm's
shell banner can even pollute command output captured by tests). `task doctor`
flags this. To converge on mise:

```bash
sudo apt-get remove -y nodejs npm           # remove apt-managed Node
# remove the NVM_DIR lines from ~/.bashrc (or ~/.zshrc), then:
rm -rf ~/.nvm ~/.config/nvm                  # remove nvm
```

## `~/.npmrc` has a `prefix` / `globalconfig` setting

A global npm `prefix`/`globalconfig` is incompatible with nvm and steers pnpm's
global bin to the wrong place. mise manages tool locations, so these are
obsolete — remove those lines from `$HOME/.npmrc`.

## "Config files … are not trusted" from mise

mise refuses to read an untrusted `mise.toml`. Run `task setup` (or
`mise trust` in the repo root) once to trust it.

## Command output has extra text, or commands hang

Arcanum runs commands through a login shell, so anything your shell startup files print ends up in the command output, and a multiplexer started there (zellij, tmux) blocks the command. `task doctor` checks for both. Guard interactive-only startup code:

```bash
if [[ $- == *i* ]]; then
  # greeter, multiplexer auto-start, key bindings
fi
```

## pnpm settings appear to be ignored

pnpm ≥ 10 no longer reads `overrides` / `onlyBuiltDependencies` from the `pnpm`
field in `package.json`. They now live in
[`projects/arcanum/pnpm-workspace.yaml`](https://github.com/duplicateguid/repo-warden/blob/main/projects/arcanum/pnpm-workspace.yaml).
Edit them there.
