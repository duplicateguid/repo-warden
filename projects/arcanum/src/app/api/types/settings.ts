import type { Cantrip } from './plugins';

export interface PRDisplayFields {
  review_decision: boolean;
  ci_status: boolean;
  diff_stats: boolean;
  age: boolean;
  target_branch: boolean;
  draft: boolean;
}

/** Selectable layout for the Pull Requests list. */
export type PRLayout = 'current' | 'a' | 'b' | 'c';

export interface RepoEntry {
  path: string;
  ecosystems?: string[];
  ecosystemPaths?: Record<string, string[]>;
}

export interface AppConfig {
  repos: RepoEntry[];
  scan_roots: string[];
  pinned_repos: string[];
  auto_sync_excluded_repos?: string[];
  server_port: number;
  refresh_interval: number;
  max_session_size_mb: number;
  terminal_emulator: string;
  pr_display: PRDisplayFields;
  pr_cache_ttl_minutes?: number;
  pr_expanded_view?: boolean;
  pr_layout?: PRLayout;
  cantrips?: Record<string, Cantrip>;
  cluster_poll_interval: number;
  auto_update?: boolean;
  /** Scheduled sync and `arc sync` remove landed and orphaned worktrees; off by default. */
  worktree_auto_prune?: boolean;
  appearance?: AppearanceConfig;
  /** AI coding CLI driven for agent workflows such as "Fix CVEs". */
  agent_cli?: AgentCli;
  claude?: ClaudeConfig;
  copilot?: CopilotConfig;
  theme: string;
}

/** AI coding CLIs arcanum can drive (config.yaml `agent_cli`). */
export type AgentCli = 'claude' | 'copilot';

/** Claude CLI settings (config.yaml `claude` section). */
export interface ClaudeConfig {
  /** Passed to `claude --model`; `default` leaves the choice to the CLI. */
  model?: string;
}

/** Copilot integration settings (config.yaml `copilot` section). */
export interface CopilotConfig {
  /** Model id used by the security tab's "Fix CVEs" workflow; `auto` lets Copilot choose. */
  model?: string;
}

/** A Copilot model the installed CLI can actually use. */
export interface CopilotModel {
  id: string;
  name: string;
}

/**
 * Copilot models available to the "Fix CVEs" workflow (GET /copilot/models).
 * `models` only contains models this account may actually use, not every
 * identifier the CLI recognises. `resolved` is the model that will actually be
 * used — a retired `configured` model is auto-upgraded, in which case
 * `corrected` is true. `source` is `cli` for a live, authoritative list from the
 * installed Copilot CLI, `stale` for real models served from an expired cache
 * because discovery is currently failing (non-authoritative, so the backend
 * does not auto-correct in this state), and `fallback` for the built-in list
 * used when discovery is unavailable.
 */
export interface CopilotModels {
  models: CopilotModel[];
  configured: string;
  resolved: string;
  corrected: boolean;
  source: string;
}

export interface AppearanceConfig {
  ui_font: string;
  ui_font_size: number;
  code_font: string;
  code_font_size: number;
  terminal_font: string;
  terminal_font_size: number;
  sidebar_icon_size: string;
  workspace_width: string;
  density: string;
  show_version?: boolean;
  skin?: string;
  /** Superseded by `skin`: still read from an older config, never written. */
  card_style?: string;
  card_font?: string;
  card_font_size?: number;
  label_custom?: boolean;
  label_ai?: boolean;
  label_state?: boolean;
  background_glyphs?: string;
}

/** Which platform-dependent features work where the server runs (`internal/platform`). */
export interface PlatformCapabilities {
  /** Operating system as Go spells it: `linux` or `darwin`. */
  os: string;
  /** The server can run as a service that `arc daemon` controls. */
  service_management: boolean;
  /** The server can replace its own binary and restart into it. */
  in_app_update: boolean;
  /** The dashboard can be served without a port in its URL. */
  bare_url: boolean;
  /** Orphaned zellij processes can be found and stopped. */
  zellij_reaper: boolean;
}

/** The running server (GET /version). */
export interface VersionInfo {
  version: string;
  /** Absent from a server older than 1.10.0: treat every feature as supported. */
  capabilities?: PlatformCapabilities;
}
