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

An **Aspect** is a plugin for the web dashboard: it adds a view and can be turned on and off.

## Turning aspects on and off

Use the **Codex** view in the dashboard, or the command line:

```bash
arc aspect list
arc aspect enable clusters
arc aspect disable achievements
```

- `arc aspect list`: what is installed, and whether it is enabled

Four aspects ship with Arcanum. They are written to `~/.config/arcanum/aspects/` when the daemon starts, and cannot be removed.

| Aspect | What it shows | State |
|--------|---------------|-------|
| `pull-requests` | Pull requests across your repositories | Core: always on, with a lock in the Codex |
| [`familiars`](../familiars/) | Agent sessions and worktrees | Core: on by default, and can be [turned off](../familiars/#turning-familiars-off). Its dock icon is hidden on a machine with neither Claude Code nor Copilot set up |
| `achievements` | Golem achievements | On by default. Its destination shows in the dock once a tracked repository is built with golem, and a golem repository's page also has an **Achievements** tab. Turned off, the destination, its page, the tab and the achievements count under **Golem stats** are all gone |
| [`clusters`](../cluster-aspect/) | Kubernetes cluster health | Off until you enable it |

The repository page's **Security** tab is built in and is not an aspect.

## Installing your own aspect

```bash
arc aspect install <source>
arc aspect update <name>
arc aspect remove <name> [--yes]
```

- `arc aspect install <source>`: local path, git or a release
- `arc aspect update <name>`: or `--all`

`install` and `update` work from the source's `aspect.yaml`, take the same [sources and safety rules as runes](../runes/#sources), and use release assets named `arc-aspect-*` and per-plugin tags `aspects/<name>/…`. An aspect you install yourself is listed in the Codex and can be enabled or disabled, but **the dashboard does not load or render its UI**.

`arc aspect info <name>` shows an aspect's manifest details, and `arc aspect list --json` prints the list as JSON.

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

## Writing a built-in aspect

Only aspects compiled into Arcanum render in the dashboard, so writing one means changing this repository. Their UI code lives in `projects/arcanum/src/app/components/`, and the manifest supplies the Codex listing. The `entrypoint` field is optional. Loading a bundle at `/api/aspects/{name}/bundle` is not supported by the dashboard: a script loaded that way cannot reach the app's React context, streaming or output panes.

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
      // Without an ID the command never finished, and the server recorded nothing.
      if (result.entryId) appendEntry({
        id: result.entryId,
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

1. **Add detection** in `server.go` — use `lookPathFn("my-tool", shellenv.ExpandedPath())` in the `New()` constructor and inject a `HasMyTool` field into repo API responses (`repo_handlers.go`).
2. **Allow the command** in `internal/jobs/command.go` — add `"my-tool "` to `allowedCommandPrefixes`.
3. **Generate the frontend types** — give the Go field a `json:"hasMyTool"` tag and run `task generate-types`; `Repository` then has it.

### 5. Bundle the Aspect with Arcanum (Optional)

To ship the aspect with arcanum:

1. Add the manifest to `internal/codex/registry/aspects/<name>/aspect.yaml` and mirror it at `plugins/aspects/<name>/aspect.yaml`
2. Register the name in `bundledAspectNames` in `internal/codex/core_aspects.go`, or with `registerBundledAspect` from its own file
3. Add the entry to `internal/codex/registry/codex.yaml` and to the root `codex.yaml`, which must be identical (a test checks both copies)

Bundled aspects are seeded to disk on server startup and cannot be removed via the Codex UI. There are two kinds:

| Kind | Registered in | Behaviour |
|------|---------------|-----------|
| **Core** | `coreAspectNames` (and `lockedAspectNames` to forbid disabling) | Essential. Enabled by default; locked ones cannot be disabled. Today: `pull-requests` and `familiars`. |
| **Optional** | `bundledAspectNames` only | Can be enabled and disabled in the Codex. Ships enabled, or disabled and hidden with `enabled: false` in the manifest. Today: `achievements` (ships enabled) and `clusters` (ships disabled). |

An `enabled` value the user set explicitly survives upgrades; a manifest with no `enabled` key takes the embedded default.

## Pitfalls

- **Parse real output.** Run the tool with `--json` and look before writing types: fields are often optional.
- **Output is mixed.** The command runner merges stderr into stdout, so cut the JSON out of the text (first `{` to last `}`) before parsing it. A failing command can still print valid JSON.
- **`streamCommand`'s `onOutput` gets one line**: `(text: string, stream: string)`, not an array.
- **Guard missing features.** Do not list a tab whose tool is not installed.
- **Keep stateful tabs mounted.** Use `forceMount` with a `display` toggle, or switching tabs discards the output.
