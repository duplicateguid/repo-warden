---
date: '2026-12-29'
title: 'API Types Generated From Go'
draft: false
icon: "sync_alt"
description: 'Generate the dashboard''s API types and notification values from the Go types with a small program in the repository, and list what stays written by hand.'
weight: 24
tags: ["architecture", "dashboard", "api", "tooling"]
params:
  status: "Accepted"
  deciders: "udit"
---

| Status | Deciders | Date |
|--------|----------|------|
| Accepted | udit | 2026-12-29 |

## Context and Problem Statement

The dashboard's TypeScript types were copies of Go structs, kept in step by hand. Nothing failed when they parted: the repository status `missing`, for example, was sent and had no place in the TypeScript type. How can the two sides be kept the same without losing what the hand-written types say: string unions, optional fields and field comments?

## Considered Options

1. **[tygo](https://github.com/gzuidhof/tygo)**, a generator that reads Go source
2. **A program in the repository** that reads the source with `go/types`
3. **Reflection**, from a test or program that imports the packages
4. **Hand-written types with a test** that compares them with Go

## Decision Outcome

Chosen option: **a program in the repository**, `internal/tsgen`. tygo 0.2.21 and it were tried on `prItem` (an unexported struct of `internal/server`), `git.RepoInfo`, `familiar.Worktree` (which embeds a struct of another package) and the notification constants:

| | tygo | `internal/tsgen` |
|---|---|---|
| Unexported structs, which most responses are | Left out | Generated |
| A type of another package | `any`, unless mapped in its configuration | Imported from the file it is generated in |
| An embedded struct | A nested field, unless tagged | Extended, or its fields written out |
| String constants as a union | For some types; `RepoStatus` stayed `string` | Always, in the order of the source |
| Labels and default preferences, which Go functions return | Not possible | Written from what the functions return |
| Without a built dashboard, which `internal/server` embeds | Fails | Works |

Reflection cannot see comments or constants, and only `internal/server` itself could use it on its unexported types. A comparing test keeps the double work.

- `typeFiles` in `internal/tsgen/table.go` lists each Go type and its TypeScript name. Generating fails on a type that is used and not listed, rather than writing a looser one.
- `omitempty` and `omitzero` make a field optional, and a pointer that is always sent can be `null`. A slice is taken to be sent as `[]`, which handlers have to see to. Comments are copied, with the names that TypeScript uses.
- The struct tag `ts` covers what the Go type does not say: `ts:"PRLayout"` for the type, `ts:",optional"` for a field that a client may leave out or an older server does not send, and `ts:"-"` for one that the dashboard does not use.
- A response is a named struct at package level. The generator does not read a type declared inside a handler or a `map[string]any`.
- `task generate-types` writes `src/app/api/generated/`, which is committed. `TestGeneratedFilesAreCurrent` generates again and compares. It is an ordinary Go test, so `task build-arcanum` runs it, and all of the fast checks do too, whatever package or path they are given.

### What stays written by hand

| Shape | Why |
|---|---|
| `GolemStatsDetail` and the types it is made of (`types/golem.ts`) | The server passes on what `gol stats --json` printed as raw JSON, and has no Go type for it |
| `Repository` (`types/repos.ts`, `components/repoCardTypes.ts`) | Put together from generated types: one TypeScript type stands for the list's answer and that of one repository, and the cards need less |
| `WorktreeDetail`, `PRBadges` | Other names for a generated type or a record of one |
| `UsageEvent` | A union of two shapes; Go decodes both into one struct |
| `InstalledPlugin`, `InstalledPluginType`, `FixStatusHandlers`, `FixProgress`, the cluster cache | Used in the dashboard only, not sent as such |
| Response bodies of one or two fields written in the functions of `src/app/api/`, such as `{ worktrees }`, `{ status }` and `{ pr }` | Go sends them as a map, which the generator does not read. The parts that are more than a basic type are generated |
| Request bodies written in the functions of `src/app/api/` | The client writes each where it sends it, with only the fields it sends. Go decodes them into structs, most declared inside a handler; the package-level ones, such as `bulkPRActionRequest`, are not listed in `typeFiles` |
| The state of a security fix, and the events of the fix and command streams | The code that reads them takes a few optional fields of several messages |
| Default models and the agent CLIs offered in `components/settings/settingsValues.ts` | Settings of the form, not API types; still copies of `internal/config` and `internal/agentcli` |
| The rules in `lib/notification-types.ts` | Logic, not data. A shared fixture tests the delivery rule on both sides |

## Consequences

### Positive

- Changing a Go field, constant or comment without generating again fails the build and the fast checks, and names the file. Generating then turns a change that the dashboard does not follow into a type error.
- An API field is described once, in Go.
- Generating takes less than a second, needs no new dependency, and works in a fresh checkout.

### Negative

- The generator is code to maintain. It refuses what it does not know, so a new kind of field can need a change to it.
- Go comments on API types are now read by frontend developers too.
- A `ts` tag is a statement that nothing checks against Go, except that the types it names exist.
