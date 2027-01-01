import type { AgentCli, AppConfig, CopilotModel, CopilotModels, PRDisplayFields, PRLayout } from '../../api/client';
import { defaultPRDisplayFields } from '../PRBadge';

export type SettingsConfigSnapshot = {
  terminal: string;
  editor: string;
  port: number;
};

/**
 * The saved settings the repository list is drawn from: `GET /api/repos` reads
 * `repos`, and the list takes its pins, frozen repositories and pull request
 * badge fields from the config read that goes with it. Add a key here when the
 * server or the list starts to read it.
 */
const REPO_LIST_SETTINGS = ['repos', 'pinned_repos', 'auto_sync_excluded_repos', 'pr_display'] as const satisfies ReadonlyArray<keyof AppConfig>;

/** Whether saving `partial` changes what the repository list shows. */
export function changesRepoList(partial: Partial<AppConfig>): boolean {
  return REPO_LIST_SETTINGS.some((key) => partial[key] !== undefined);
}

/** Returns `singular` when `count` is exactly 1, otherwise the plural form
 * (defaults to `singular + "s"`). Used for user-visible result messages. */
export function pluralize(count: number, singular: string, plural = `${singular}s`): string {
  return count === 1 ? singular : plural;
}

/** Human-readable label for the cluster poll interval, expressed in seconds. */
export function formatClusterPollInterval(seconds: number): string {
  if (seconds === 0) return 'Disabled';
  if (seconds < 60) return `Every ${seconds}s`;
  return `Every ${Math.floor(seconds / 60)} min`;
}

export function formatRefreshInterval(mins: number): string {
  if (mins === 0) return 'Disabled';
  if (mins < 60) return `Every ${mins} minutes`;
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  if (m > 0) return `Every ${h}h ${m}m`;
  const hourSuffix = h > 1 ? 's' : '';
  return `Every ${h} hour${hourSuffix}`;
}

/**
 * Default Copilot model for the security tab's "Fix CVEs" workflow, mirroring
 * the backend default (DefaultCopilotModel in the Go config package).
 */
export const DEFAULT_COPILOT_MODEL = 'claude-opus-5';

/** Agent CLI used when none is configured, mirroring the backend default. */
export const DEFAULT_AGENT_CLI: AgentCli = 'claude';

/**
 * Claude model used when none is configured: `default` passes no `--model`
 * flag, leaving the choice to the Claude CLI's own configuration.
 */
export const DEFAULT_CLAUDE_MODEL = 'default';

/** Agent CLIs offered in Settings, mirroring agentcli.Supported in Go. */
export const AGENT_CLI_OPTIONS: ReadonlyArray<{ id: AgentCli; name: string }> = [
  { id: 'claude', name: 'Claude' },
  { id: 'copilot', name: 'GitHub Copilot' },
];

/** Model aliases the Claude CLI accepts, mirroring agentcli.ClaudeModels in Go. */
export const CLAUDE_MODEL_OPTIONS: ReadonlyArray<CopilotModel> = [
  { id: DEFAULT_CLAUDE_MODEL, name: 'CLI default' },
  { id: 'opus', name: 'Opus' },
  { id: 'sonnet', name: 'Sonnet' },
  { id: 'haiku', name: 'Haiku' },
];

/** The configured agent CLI, falling back to the default for unknown values. */
export function getAgentCli(cfg: Pick<AppConfig, 'agent_cli'> | null): AgentCli {
  return cfg?.agent_cli === 'copilot' ? 'copilot' : DEFAULT_AGENT_CLI;
}

/**
 * Options for the Claude model selector. A hand-edited model id that is not
 * one of the known aliases is kept selectable rather than silently replaced.
 */
export function buildClaudeModelOptions(current: string): CopilotModel[] {
  const options = [...CLAUDE_MODEL_OPTIONS];
  if (current && !options.some((m) => m.id === current)) {
    options.push({ id: current, name: current });
  }
  return options;
}

/**
 * Options for the Copilot model selector. The backend only reports models the
 * installed CLI can actually use, so the list is rendered as-is rather than
 * being padded with identifiers that would be rejected. A saved-but-retired
 * model is appended, flagged as unavailable, so the user can still see what
 * config.yaml holds. Returns an empty list when discovery produced nothing, in
 * which case the caller falls back to a free-text input.
 */
export function buildCopilotModelOptions(models: CopilotModel[], current: string): CopilotModel[] {
  if (models.length === 0) return [];
  if (!current || models.some((m) => m.id === current)) return models;
  return [...models, { id: current, name: `${current} (unavailable)` }];
}

/** True when the saved Copilot model is retired and the backend substituted another. */
export function isCopilotModelStale(models: CopilotModels | null, current: string): boolean {
  if (!models?.corrected) return false;
  return !models.models.some((m) => m.id === current);
}

/**
 * Notice explaining where the model list came from when it is not the live CLI
 * catalogue. `cli` is authoritative and needs no notice; any other source does,
 * including a value this build does not know about yet.
 */
export function getCopilotSourceNotice(source: string | undefined): string | null {
  if (!source || source === 'cli') return null;
  if (source === 'stale') {
    return 'The Copilot CLI is not responding — showing your last known model list, which may be out of date.';
  }
  if (source === 'fallback') {
    return 'Could not read the model list from the Copilot CLI — showing a built-in list.';
  }
  return 'This model list did not come from the Copilot CLI and may be out of date.';
}

export type DerivedSettingsState = {
  terminalEmulator: string;
  editor: string;
  refreshInterval: number;
  clusterPollInterval: number;
  serverPort: number;
  sessionSizeMB: number;
  copilotModel: string;
  prDisplay: PRDisplayFields;
  prLayout: PRLayout;
  prCacheTTL: number;
  prExpanded: boolean;
  prevConfig: SettingsConfigSnapshot;
};

export function deriveSettingsState(cfg: AppConfig): DerivedSettingsState {
  const terminalEmulator = cfg.terminal_emulator || '';
  const editor = cfg.editor || '';
  const serverPort = cfg.server_port || 8420;

  return {
    terminalEmulator,
    editor,
    refreshInterval: cfg.refresh_interval ?? 30,
    clusterPollInterval: cfg.cluster_poll_interval ?? 300,
    serverPort,
    sessionSizeMB: cfg.max_session_size_mb ?? 2,
    copilotModel: cfg.copilot?.model || DEFAULT_COPILOT_MODEL,
    prDisplay: cfg.pr_display ?? defaultPRDisplayFields,
    prLayout: cfg.pr_layout ?? 'current',
    prCacheTTL: cfg.pr_cache_ttl_minutes ?? 120,
    prExpanded: cfg.pr_expanded_view === true,
    prevConfig: {
      terminal: terminalEmulator,
      editor,
      port: serverPort,
    },
  };
}

/** The weight budget used when none is configured, and the lowest one accepted, mirroring the Go config package. */
export const DEFAULT_WEIGHT_BUDGET_TOKENS = 8000;
export const MIN_WEIGHT_BUDGET_TOKENS = 1000;
