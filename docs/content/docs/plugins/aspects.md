---
title: "Aspects"
description: "Dashboard widgets, detail panes, and visual plugins."
icon: "palette"
draft: false
toc: true
weight: 4
tags: ["aspects", "plugins", "dashboard", "ui"]
keywords: ["aspect", "visual plugin", "detail pane", "widget", "theme"]
---

An **Aspect** is a visual plugin that extends the Arcanum web dashboard — adding detail panes, widgets, or whole dashboard destinations.

## Current Status

Aspects are implemented with a **manifest-driven discovery** model. Each aspect lives in its own directory under `~/.config/arcanum/aspects/<name>/` with an `aspect.yaml` manifest. Bundled aspects are embedded in the binary and written there on startup:

| Aspect | Type | State |
|--------|------|-------|
| `pull-requests` | `full-page` | Core and locked: always enabled |
| `achievements` | `full-page` | Enabled by default, and can be turned off. Its destination shows in the dock once a tracked repository is built with golem. A golem repository's page also has an **Achievements** tab. Turned off, the destination, its route, the tab and the achievements count under **Golem stats** are all gone |
| [`familiars`]({{< ref "familiars" >}}) | `full-page` | Core: enabled by default and can be [disabled]({{< ref "familiars" >}}#turning-familiars-off). Its dock icon is hidden on a machine without a Claude Code session registry |
| [`clusters`]({{< ref "cluster-aspect" >}}) | `dashboard-widget` | Optional: disabled until you enable it |

The repo page's **Security** tab is built into the app and is not toggled by an aspect.

`arc aspect install` and `arc aspect update` work from the source's `aspect.yaml`. An aspect you install yourself is listed in the Codex and can be enabled or disabled, but the dashboard does not load or render its UI.

### Inline vs. Bundled Aspects

There are two implementation strategies for aspects:

| Strategy | UI Code Lives In | Best For |
|----------|-----------------|----------|
| **Inline** | Main arcanum app (`src/app/components/`) | Core aspects tightly integrated with host infrastructure |
| **External bundle** | Self-contained JS file served at `/api/aspects/{name}/bundle` | Nothing yet: the dashboard does not load it |

**All current aspects use the inline strategy.** The manifest still lives in `~/.config/arcanum/aspects/` for Codex discovery and metadata display, but the actual UI is compiled into the main application. The `entrypoint` field in the manifest is optional for inline aspects.

## Writing an Inline Aspect

This is the recommended approach for aspects that need access to arcanum's shared infrastructure (session persistence, SSE streaming, output panes).

### 1. Create the Manifest

Create `internal/codex/registry/aspects/<name>/aspect.yaml` (the embedded copy) and an identical mirror at `plugins/aspects/<name>/aspect.yaml`; a test fails if they differ:

```yaml
apiVersion: arcanum.dev/v1
name: my-aspect
version: 1.0.0
shortDescription: "One-line description"
type: detail-pane
tabs:
  - id: main
    label: Main
    icon: layout-dashboard
```

The `entrypoint` field is **optional** for inline aspects. If omitted, the manifest serves as metadata only.

### 2. Create the Component

Create `projects/arcanum/src/app/components/MyAspectTab.tsx`. Follow the **GolemOpsTab pattern**:

```tsx
import { useState, useCallback } from 'react';
import type { Repository } from './RepoCard';
import { SessionOutputPane } from './SessionOutputPane';
import { useSessionOutput } from '../hooks/useSessionOutput';
import { streamCommand, buildStreamCallbacks } from '../lib/command-stream';
import { generateId } from '../lib/id';

export function MyAspectTab({ repo }: { repo: Repository }) {
  const sessionOutput = useSessionOutput({
    repoId: repo.id,
    tabName: 'my-aspect',
  });
  const { output, setOutput, running, setRunning, isLoading,
          appendEntry, handleOutputClick, outputRef, handleScroll } = sessionOutput;
  const callbacks = buildStreamCallbacks(setOutput);

  const runCommand = useCallback(async () => {
    if (running) return;
    setOutput(prev => [...prev, { text: '$ my-tool status', stream: 'command' }]);
    setRunning(true);
    try {
      const result = await streamCommand({
        command: 'my-tool status',
        repo: repo.path,
        tab: 'my-aspect',
        source: 'my-aspect:status',
        ...callbacks,
      });
      appendEntry({
        id: generateId(),
        timestamp: new Date().toISOString(),
        tab: 'my-aspect',
        command: 'my-tool status',
        output: result.output,
        exit_code: result.exitCode,
        duration: result.duration,
        source: 'my-aspect:status',
      });
    } catch (err) {
      setOutput(prev => [...prev, {
        text: `Error: ${err instanceof Error ? err.message : 'Unknown'}`,
        stream: 'stderr',
      }]);
    } finally {
      setRunning(false);
    }
  }, [running, repo.path]);

  return (
    <div className="flex flex-col h-full">
      <div className="p-4 border-b border-[#414868]">
        <button onClick={runCommand} disabled={running}>Run</button>
      </div>
      <SessionOutputPane
        output={output}
        running={running}
        isLoading={isLoading}
        emptyMessage="Click Run to start"
        onExpand={handleOutputClick}
        onScroll={handleScroll}
        outputRef={outputRef}
      />
    </div>
  );
}
```

### 3. Wire Into RepoDetailContent

In `RepoDetailContent.tsx` (the presentational tabs rendered full-page by the `/repo/:repoId` route via `views/RepoDetailView.tsx`):

1. Import the component: `import { MyAspectTab } from './MyAspectTab';`
2. Add a conditional entry to the `navItems` list (if the tool has a detection flag):
   ```tsx
   ...(repo.hasMyTool ? [{ id: 'my-aspect', label: 'My Aspect', icon: Wrench, accent: 'var(--arc-accent-cyan)' }] : []),
   ```
3. Add the tab content:
   ```tsx
   {repo.hasMyTool && (
     <TabsContent value="my-aspect" forceMount
       style={{ display: activeTab === 'my-aspect' ? undefined : 'none' }}>
       <MyAspectTab key={repo.id} repo={repo} />
     </TabsContent>
   )}
   ```

### 4. Backend Integration

If the aspect depends on an external CLI tool:

1. **Add detection** in `server.go` — use `lookPathFn("my-tool", buildExpandedPath())` in the `New()` constructor and inject a `HasMyTool` field into repo API responses.
2. **Allow the command** in `command_runner.go` — add `"my-tool "` to `allowedCommandPrefixes`.
3. **Add to frontend types** — add `hasMyTool: boolean` to the `Repository` interface in `client.ts` and `RepoCard.tsx`.

### 5. Bundle the Aspect with Arcanum (Optional)

To ship the aspect with arcanum:

1. Add the manifest to `internal/codex/registry/aspects/<name>/aspect.yaml` and mirror it at `plugins/aspects/<name>/aspect.yaml`
2. Register the name in `bundledAspectNames` in `internal/codex/core_aspects.go`
3. Add the entry to `internal/codex/registry/codex.yaml` and to the root `codex.yaml`, which must be identical (a test checks both copies)

Bundled aspects are seeded to disk on server startup and cannot be removed via the Codex UI. There are two kinds:

| Kind | Registered in | Behaviour |
|------|---------------|-----------|
| **Core** | `coreAspectNames` (and `lockedAspectNames` to forbid disabling) | Essential. Enabled by default; locked ones cannot be disabled. Today: `pull-requests` and `familiars`. |
| **Optional** | `bundledAspectNames` only | Can be enabled and disabled in the Codex. Ships enabled, or disabled and hidden with `enabled: false` in the manifest. Today: `achievements` (ships enabled) and `clusters` (ships disabled). |

An `enabled` value the user set explicitly survives upgrades; a manifest with no `enabled` key takes the embedded default.

## Aspect Types

| Type | Description | Used by |
|------|-------------|---------|
| `detail-pane` | Adds tabs to the repo detail side panel | — |
| `dashboard-widget` | Adds a panel or destination to the dashboard | `clusters` |
| `full-page` | Adds a dashboard destination of its own | `pull-requests`, `familiars`, `achievements` |

The manifest parser also accepts the types `animation-layer` and `theme`, but the dashboard renders nothing for them.

## Manifest Reference

```yaml
apiVersion: arcanum.dev/v1          # Required — must be arcanum.dev/v1
name: my-aspect                     # Required — must match directory name; see below
version: 1.0.0                      # Required — semver
shortDescription: "Short desc"      # Required — one line
longDescription: >                  # Optional — multi-line
  Extended description.
author: username                    # Optional
type: detail-pane                   # Required — see Aspect Types
entrypoint: ./dist/bundle.js        # Optional — relative path inside the aspect directory, or "inline"
enabled: true                       # Optional — default true
tabs:                               # Optional — for detail-pane aspects
  - id: health
    label: Health
    icon: heart-pulse               # Lucide icon name
hooks:                              # Optional
  install: npm run build
  update: npm run build
```

`name` starts with a letter or digit, followed by letters, digits, `.`, `_` or `-`, and cannot contain `..`. An `entrypoint` that is absolute or leads outside the aspect directory is rejected, and it must be a regular file. An install hook may build it, but an aspect whose entrypoint is still missing afterwards is not loaded.

`arc aspect install` and `arc aspect update` follow the same [release lookup and safety rules]({{< ref "architecture" >}}#installation-sources) as runes, with release assets named `arc-aspect-*` and per-plugin tags `aspects/<name>/…`.

## Pitfalls and Lessons Learned

The following pitfalls apply to anyone writing aspects.

### Don't Use Dynamic Bundle Loading for Core Aspects

An early attempt loaded aspect UI code as self-contained IIFE bundles via `<script>` tag injection. This approach failed because:

- **`process.env.NODE_ENV` is undefined** in dynamically loaded scripts. Libraries like recharts and d3 reference it at module init time, causing `ReferenceError: process is not defined`.
- **React context is lost.** Dynamically loaded bundles can't access the host app's React context, hooks, or shared state. Exposing `window.React` etc. is fragile.
- **Runtime errors in `<script>` tags don't trigger `onerror`** — only network errors do, making debugging extremely difficult.
- **No access to host infrastructure.** Session persistence (`useSessionOutput`), SSE streaming (`streamCommand`), and the shared output pane (`SessionOutputPane`) must be reimplemented from scratch in each bundle, losing battle-tested behavior.

**Use inline components instead** for anything that needs the host's streaming, session, or UI infrastructure.

### Match Your Types to Actual CLI Output

When integrating a CLI tool with `--json` output, **always test with real output** rather than guessing the schema:

```bash
my-tool status --json 2>/dev/null | python3 -c "import json,sys; print(json.dumps(json.load(sys.stdin), indent=2))"
```

Common mismatches:
- Fields may be absent depending on the repo (e.g., `components` only appears when source helpers are configured)
- Array field names differ from what you'd expect (`results` vs. `validators`)
- Some fields are optional and won't appear in every response

### Handle Stderr Mixed Into Stdout

The command runner merges stderr into stdout (`cmd.Stderr = cmd.Stdout`). When parsing JSON from command output:

```typescript
// BAD — breaks if stderr lines like "Error: validation failed" are appended
const parsed = JSON.parse(collected.join('\n'));

// GOOD — extract the JSON object from mixed output
const raw = collected.join('\n');
const firstBrace = raw.indexOf('{');
const lastBrace = raw.lastIndexOf('}');
if (firstBrace >= 0 && lastBrace > firstBrace) {
  const parsed = JSON.parse(raw.slice(firstBrace, lastBrace + 1));
}
```

Commands that fail validation can still produce valid JSON on stdout — a nonzero exit code doesn't mean no output.

### streamCommand Callback Signatures

`streamCommand`'s `onOutput` callback receives `(text: string, stream: string)`, **not** an array of `OutputLine`. This is a common mistake when copying from `buildStreamCallbacks`:

```typescript
// WRONG — iterates over characters of the string
onOutput: (lines) => { for (const l of lines) collected.push(l.text); }

// RIGHT — text is a single line string
onOutput: (text) => { collected.push(text); }
```

### Tab Visibility Must Handle Missing Features

When a tab depends on a feature that may not exist (e.g., a CLI tool not installed, or optional JSON fields), always guard:

```tsx
// In RepoDetailContent — don't list the tab if the tool isn't available
...(repo.hasMyTool ? [{ id: 'my-tab', label: 'My Tab', icon: Wrench }] : []),

// In the component — handle missing/optional data gracefully
const items = status?.components?.items ?? [];
```

### Use forceMount with display toggle for Stateful Tabs

Tabs that hold state (running commands, output history) should use `forceMount` to prevent unmount/remount when switching tabs:

```tsx
<TabsContent value="my-tab" forceMount
  style={{ display: activeTab === 'my-tab' ? undefined : 'none' }}>
  <MyTab key={repo.id} repo={repo} />
</TabsContent>
```

Without `forceMount`, switching away from a tab and back destroys all state.

## CLI Reference

```bash
arc aspect list [--json]          # List installed aspects
arc aspect info <name>            # Show aspect details
arc aspect enable <name>          # Enable
arc aspect disable <name>         # Disable without removing
arc aspect install <source>       # Install from a local path, git or a release
arc aspect update <name>|--all    # Update from source
arc aspect remove <name> [--yes]  # Remove (asks first unless --yes)
```

Aspects can also be enabled and disabled in the Codex view in the dashboard, which shows each aspect's version, type and tabs. Core aspects display a blue "core" badge. Bundled aspects (core or optional) cannot be removed there; optional ones such as `clusters` can be enabled and disabled.

## Filesystem Layout

```
~/.config/arcanum/aspects/
├── achievements/
│   └── aspect.yaml
├── clusters/
│   └── aspect.yaml               # Manifest (metadata only for inline aspects)
├── familiars/
│   └── aspect.yaml
├── pull-requests/
│   └── aspect.yaml
└── my-custom-aspect/
    ├── aspect.yaml               # Manifest with entrypoint
    └── dist/
        └── bundle.js             # Self-contained JS file (not loaded by the dashboard)
```