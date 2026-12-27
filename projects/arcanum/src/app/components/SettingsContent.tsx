import { createContext, useContext, useState, useEffect, useRef, useCallback } from 'react';
import { Plus, X, FolderOpen, Terminal, Clock, Monitor, Sparkles, AlertTriangle, Zap, Star, Hexagon, Wind, Orbit, GitPullRequest, Gem, HardDrive, Globe, SwatchBook, Bell, LoaderCircle, Download, Type, Minus, RotateCcw, PanelLeft, RectangleHorizontal, Rows3, ChevronDown, Tag } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { SecondaryNavItem } from '../shell/SecondaryRail';
import { ShellRail } from '../shell/skinnedNav';
import { Switch } from '@loom/ui/switch';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@loom/ui/collapsible';
import { Button } from '@loom/ui/button';
import { Input } from '@loom/ui/input';
import { Label } from '@loom/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@loom/ui/select';
import { api, type AgentCli, type AppConfig, type CopilotModel, type CopilotModels, type PRDisplayFields, type PRLayout, type SearchPRInfo } from '../api/client';
import { PRGroup } from './pr/PRRows';
import { defaultPRDisplayFields } from './PRBadge';
import { AppearancePreview } from './AppearancePreview';
import { CardLabelSettings } from './CardLabelSettings';
import { SkinPicker } from './SkinPicker';
import { BLOCK_PANEL_CLASS, TILE_PANEL_CLASS } from './settingsPanelClasses';
import { SEARCH_SKIP, normalizeQuery, searchGroup, searchable, useSettingsSearch } from './settingsSearch';
import { OpenSurfaces, Surface } from '../skins/primitives/Surface';
import { toast } from 'sonner';
import type { AnimationLayers } from './BackgroundAnimation';
import { useTheme } from '../context/ThemeContext';
import { useAppearance } from '../context/AppearanceContext';
import { FONT_GROUPS, SIZE_LIMITS, resolveFontStack, clampFontSize, type FontGroup, type BackgroundGlyphs, type SidebarIconSize, type WorkspaceWidth } from '../lib/fonts';
import { useSkin } from '../skins/useSkin';
import { THEMES, THEME_IDS } from '../lib/themes';
import { NotificationSettings } from './notifications/NotificationSettings';
import { isAutoReloadEnabled, setAutoReloadEnabled } from '../hooks/useAutoReloadOnUpdate';

type SettingsContentProps = Readonly<{
  animationEnabled: boolean;
  onAnimationToggle: (enabled: boolean) => void;
  animationLayers: AnimationLayers;
  onLayersChange: (layers: AnimationLayers) => void;
  onConfigChanged?: () => void;
  /** Whether the optional clusters aspect is enabled; gates its settings. */
  clustersEnabled?: boolean;
  /** Header search text; while set, matches from every section are listed. */
  searchQuery?: string;
}>;

export type SettingsConfigSnapshot = {
  terminal: string;
  port: number;
};

function useDebounce<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return debounced;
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
  const serverPort = cfg.server_port || 8420;

  return {
    terminalEmulator,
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
      port: serverPort,
    },
  };
}

function getLocalStorageBoolean(key: string, defaultValue = true): boolean {
  try {
    const value = localStorage.getItem(key);
    return value === null ? defaultValue : value !== 'false';
  } catch {
    return defaultValue;
  }
}

function setLocalStorageBoolean(key: string, value: boolean): void {
  try {
    localStorage.setItem(key, String(value));
  } catch {
    // Ignore storage errors and keep the in-memory preference.
  }
}

type Setter<T> = (value: T) => void;
type SaveConfig = (partial: Partial<AppConfig>, options?: { showToast?: boolean }) => Promise<AppConfig | null>;

type SettingsLoadActions = {
  initialLoadRef: React.RefObject<boolean>;
  prevConfigRef: React.RefObject<SettingsConfigSnapshot | null>;
  setLoading: Setter<boolean>;
  setConfig: Setter<AppConfig | null>;
  setTerminalEmulator: Setter<string>;
  setRefreshInterval: Setter<number>;
  setClusterPollInterval: Setter<number>;
  setServerPort: Setter<number>;
  setSessionSizeMB: Setter<number>;
  setCopilotModel: Setter<string>;
  setPrDisplay: Setter<PRDisplayFields>;
  setPrLayout: Setter<PRLayout>;
  setPrCacheTTL: Setter<number>;
  setPrExpanded: Setter<boolean>;
};

function applyLoadedSettings(cfg: AppConfig, actions: SettingsLoadActions): void {
  const settings = deriveSettingsState(cfg);

  actions.setConfig(cfg);
  actions.setTerminalEmulator(settings.terminalEmulator);
  actions.setRefreshInterval(settings.refreshInterval);
  actions.setClusterPollInterval(settings.clusterPollInterval);
  actions.setServerPort(settings.serverPort);
  actions.setSessionSizeMB(settings.sessionSizeMB);
  actions.setCopilotModel(settings.copilotModel);
  actions.setPrDisplay(settings.prDisplay);
  actions.setPrLayout(settings.prLayout);
  actions.setPrCacheTTL(settings.prCacheTTL);
  actions.setPrExpanded(settings.prExpanded);
  actions.prevConfigRef.current = settings.prevConfig;
}

function useLoadSettings(actions: SettingsLoadActions): void {
  useEffect(() => {
    actions.initialLoadRef.current = true;
    actions.setLoading(true);
    api.getConfig()
      .then((cfg) => {
        applyLoadedSettings(cfg, actions);
        setTimeout(() => { actions.initialLoadRef.current = false; }, 100);
      })
      .catch((err) => {
        toast.error(`Failed to load settings: ${err instanceof Error ? err.message : 'Unknown error'}`);
      })
      .finally(() => actions.setLoading(false));
  }, []);
}

type DebouncedSaveInputs = {
  initialLoadRef: React.RefObject<boolean>;
  prevConfigRef: React.RefObject<SettingsConfigSnapshot | null>;
  debouncedTerminal: string;
  debouncedPort: number;
  saveConfig: SaveConfig;
};

function useDebouncedConfigSaves(inputs: DebouncedSaveInputs): void {
  const { initialLoadRef, prevConfigRef, saveConfig } = inputs;

  useEffect(() => {
    if (initialLoadRef.current || !prevConfigRef.current) return;
    if (inputs.debouncedTerminal !== prevConfigRef.current.terminal) {
      prevConfigRef.current.terminal = inputs.debouncedTerminal;
      void saveConfig({ terminal_emulator: inputs.debouncedTerminal });
    }
  }, [initialLoadRef, inputs.debouncedTerminal, prevConfigRef, saveConfig]);

  useEffect(() => {
    if (initialLoadRef.current || !prevConfigRef.current) return;
    if (inputs.debouncedPort !== prevConfigRef.current.port && inputs.debouncedPort > 0) {
      prevConfigRef.current.port = inputs.debouncedPort;
      void saveConfig({ server_port: inputs.debouncedPort });
    }
  }, [initialLoadRef, inputs.debouncedPort, prevConfigRef, saveConfig]);
}

/**
 * Loads the Copilot model list while Copilot is the selected agent CLI, so a
 * Claude-only machine never makes the daemon probe a Copilot CLI it may not
 * have. Discovery failures are not fatal: the state stays `null` so the field
 * degrades to a free-text input.
 */
function useCopilotModels(enabled: boolean): CopilotModels | null {
  const [models, setModels] = useState<CopilotModels | null>(null);

  useEffect(() => {
    if (!enabled) return undefined;
    let cancelled = false;
    api.getCopilotModels()
      .then((result) => {
        if (!cancelled) setModels(result);
      })
      .catch(() => {
        if (!cancelled) setModels(null);
      });
    return () => { cancelled = true; };
  }, [enabled]);

  return models;
}

const agentCliDescription = 'The AI coding CLI arcanum runs for agent workflows, such as the Security tab\u2019s \u201cFix CVEs\u201d. It must be installed and signed in on this machine.';

/** Picker for the agent CLI, plus the model the Claude CLI should use. */
function AgentCliFields({
  cli,
  claudeModel,
  onCliChange,
  onClaudeModelChange,
}: Readonly<{
  cli: AgentCli;
  claudeModel: string;
  onCliChange: Setter<AgentCli>;
  onClaudeModelChange: Setter<string>;
}>) {
  return (
    <>
      <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
        <label htmlFor="settings-agent-cli" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
          AI CLI
        </label>
        <select
          id="settings-agent-cli"
          value={cli}
          onChange={(e) => onCliChange(e.target.value === 'copilot' ? 'copilot' : 'claude')}
          className={copilotFieldClassName}
        >
          {AGENT_CLI_OPTIONS.map((option) => (
            <option key={option.id} value={option.id}>{option.name}</option>
          ))}
        </select>
        <p className="text-xs text-[var(--arc-text-muted)]">{agentCliDescription}</p>
      </Surface>
      {cli === 'claude' && (
        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
          <label htmlFor="settings-claude-model" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
            <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
            Claude Model
          </label>
          <select
            id="settings-claude-model"
            value={claudeModel}
            onChange={(e) => onClaudeModelChange(e.target.value)}
            className={copilotFieldClassName}
          >
            {buildClaudeModelOptions(claudeModel).map((model) => (
              <option key={model.id} value={model.id}>{model.name}</option>
            ))}
          </select>
          <p className="text-xs text-[var(--arc-text-muted)]">
            Passed to the Claude CLI as <code>--model</code>. &ldquo;CLI default&rdquo; passes no flag and uses whatever model your Claude CLI is configured for.
          </p>
        </Surface>
      )}
    </>
  );
}

const copilotFieldClassName = 'w-full px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm';

/**
 * Picker for the model arcanum passes to the Copilot CLI. Renders a select
 * built from the discovered models, or a free-text input when discovery
 * returned nothing so a model id can still be entered by hand.
 */
function CopilotModelField({
  value,
  models,
  onChange,
  onCommit,
}: Readonly<{
  value: string;
  models: CopilotModels | null;
  onChange: Setter<string>;
  onCommit: Setter<string>;
}>) {
  const options = buildCopilotModelOptions(models?.models ?? [], value);
  const sourceNotice = getCopilotSourceNotice(models?.source);

  return (
    <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
      <label htmlFor="settings-copilot-fix-model" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
        <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
        Copilot Model
      </label>
      {options.length > 0 ? (
        <select
          id="settings-copilot-fix-model"
          value={value}
          onChange={(e) => {
            onChange(e.target.value);
            onCommit(e.target.value);
          }}
          className={copilotFieldClassName}
        >
          {options.map((model) => (
            <option key={model.id} value={model.id}>{model.name}</option>
          ))}
        </select>
      ) : (
        <input
          id="settings-copilot-fix-model"
          type="text"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={(e) => onCommit(e.target.value)}
          placeholder={DEFAULT_COPILOT_MODEL}
          className={copilotFieldClassName}
        />
      )}
      <p className="text-xs text-[var(--arc-text-muted)]">
        The AI model arcanum passes to the Copilot CLI. Only models available to your Copilot account are listed; choose &ldquo;Auto&rdquo; to let Copilot pick.
      </p>
      {isCopilotModelStale(models, value) && models ? (
        <div className="flex items-start gap-2 p-2.5 rounded-md bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20">
          <AlertTriangle className="w-4 h-4 text-[var(--arc-accent-gold)] shrink-0 mt-0.5" />
          <p className="text-xs text-[var(--arc-accent-gold)]/80">
            {`${value} is no longer available — ${models.resolved} will be used instead.`}
          </p>
        </div>
      ) : null}
      {sourceNotice ? (
        <p className="text-xs text-[var(--arc-text-muted)] italic">
          {sourceNotice}
        </p>
      ) : null}
    </Surface>
  );
}

const DISPLAY_FIELDS_TITLE = 'Display Fields';
const PANE_BEHAVIOUR_TITLE = 'Pane Behaviour';
const SOFTWARE_UPDATES_TITLE = 'Software Updates';

const SearchingContext = createContext(false);

/**
 * One section of Settings. While searching it is mounted whichever rail item is
 * selected, under its own heading.
 */
function SettingsPanel({ id, className, children }: Readonly<{ id: SectionId; className: string; children: React.ReactNode }>) {
  const searching = useContext(SearchingContext);
  const title = SECTION_LABELS[id];
  return (
    <TabsContent value={id} forceMount={searching || undefined} {...searchGroup(title)} className={`flex-1 min-w-0 min-h-0 overflow-y-auto ${className}`}>
      {searching && <h2 className="mb-4 text-base font-semibold text-[var(--arc-text-primary)]">{title}</h2>}
      {children}
    </TabsContent>
  );
}

/**
 * A titled, collapsible block for the Appearance tab. Sections default to
 * collapsed to keep the tab short; each section's open/closed state is persisted
 * in localStorage under `storageKey` so it is remembered across sessions.
 */
function CollapsibleSection({
  title,
  icon,
  storageKey,
  children,
}: Readonly<{
  title: string;
  icon?: React.ReactNode;
  storageKey: string;
  children: React.ReactNode;
}>) {
  const [open, setOpen] = useState(() => getLocalStorageBoolean(storageKey, false));
  // A search opens every section without touching the remembered state.
  const searching = useContext(SearchingContext);

  const handleOpenChange = (next: boolean) => {
    if (searching) return;
    setOpen(next);
    setLocalStorageBoolean(storageKey, next);
  };

  return (
    <Collapsible asChild open={searching || open} onOpenChange={handleOpenChange}>
    <Surface as="div" {...searchGroup(title)} className="rounded-lg p-0 border-[var(--arc-border)]/50 bg-[var(--arc-bg-surface)]/40">
      <CollapsibleTrigger className="flex w-full items-center justify-between gap-2 px-4 py-3 text-sm font-medium text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] transition-colors">
        <span className="flex items-center gap-2">
          {icon}
          {title}
        </span>
        <ChevronDown className={`w-4 h-4 shrink-0 text-[var(--arc-text-muted)] transition-transform duration-200 ${open ? 'rotate-180' : ''}`} />
      </CollapsibleTrigger>
      <CollapsibleContent className="px-4 pb-4 pt-1 space-y-4">
        {children}
      </CollapsibleContent>
    </Surface>
    </Collapsible>
  );
}

const SECTION_LABELS = {
  general: 'General',
  repositories: 'Repositories',
  appearance: 'Appearance',
  'pull-requests': 'Pull Requests',
  updates: 'Updates',
  notifications: 'Notifications',
} as const;

type SectionId = keyof typeof SECTION_LABELS;

function getSettingsSections(): SecondaryNavItem[] {
  return [
    { id: 'general', label: SECTION_LABELS.general, icon: Monitor, accent: 'var(--arc-accent-cyan)' },
    { id: 'repositories', label: SECTION_LABELS.repositories, icon: FolderOpen, accent: 'var(--arc-accent-blue)' },
    { id: 'appearance', label: SECTION_LABELS.appearance, icon: Sparkles, accent: 'var(--arc-accent-purple)' },
    { id: 'pull-requests', label: SECTION_LABELS['pull-requests'], icon: GitPullRequest, accent: 'var(--arc-accent-cyan)' },
    { id: 'updates', label: SECTION_LABELS.updates, icon: Download, accent: 'var(--arc-accent-cyan)' },
    { id: 'notifications', label: SECTION_LABELS.notifications, icon: Bell, accent: 'var(--arc-accent-green)' },
  ];
}

function renderSettingsBody(loading: boolean, content: React.ReactNode): React.ReactNode {
  if (!loading) return content;
  return (
    <div className="flex items-center justify-center py-16">
      <div className="w-6 h-6 border-2 border-[var(--arc-accent-cyan)] border-t-transparent rounded-full animate-spin" />
    </div>
  );
}

function invokeOnEnter(event: React.KeyboardEvent, action: () => void): void {
  if (event.key === 'Enter') action();
}

function renderScanRoots(config: AppConfig | null, onRemove: (root: string) => void): React.ReactNode {
  const roots = config?.scan_roots ?? [];
  if (roots.length === 0) {
    return <p className="text-sm text-[var(--arc-text-muted)] italic py-2">No scan roots configured</p>;
  }
  return (
    <div className="space-y-1.5">
      {roots.map((root) => (
        <div key={root} className="flex items-center justify-between px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]/50 group">
          <span className="text-sm text-[var(--arc-text-primary)] font-mono truncate mr-3">{root}</span>
          <button
            onClick={() => onRemove(root)}
            className="p-1 rounded text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/10 opacity-0 group-hover:opacity-100 transition-all"
            title="Remove scan root"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
}

function getRepoName(repoPath: string): string {
  return repoPath.split('/').pop() || repoPath;
}

function renderTrackedRepos(config: AppConfig | null, onRemove: (path: string) => void): React.ReactNode {
  const repos = config?.repos ?? [];
  if (repos.length === 0) {
    return <p className="text-sm text-[var(--arc-text-muted)] italic py-2">No repositories tracked</p>;
  }
  return (
    <div className="space-y-1 flex-1 min-h-0 overflow-y-auto pr-1">
      {repos.map((repo) => {
        const repoPath = repo.path;
        return (
          <div key={repoPath} className="flex items-center justify-between px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]/50 group">
            <div className="truncate mr-3">
              <span className="text-sm text-[var(--arc-text-primary)]">{getRepoName(repoPath)}</span>
              <span className="text-xs text-[var(--arc-text-muted)] ml-2 font-mono">{repoPath}</span>
            </div>
            <button
              onClick={() => onRemove(repoPath)}
              className="p-1 rounded text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/10 opacity-0 group-hover:opacity-100 transition-all shrink-0"
              title="Remove repository"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
}

function getRepositoryCount(config: AppConfig | null): number {
  return config?.repos?.length ?? 0;
}

function getDimmedClass(enabled: boolean): string {
  return enabled ? '' : 'opacity-40 pointer-events-none';
}

function areArrivalEffectsEnabled(layers: AnimationLayers): boolean {
  return layers.orbs && layers.glyphs && layers.connections;
}

function isEnergyOrbsDisabled(layers: AnimationLayers): boolean {
  return !layers.glyphs || !layers.connections;
}

function getDisplayFieldsDescription(ownPullRequestList: boolean): string {
  const description = 'PR number is always shown. Toggle optional fields below';
  return ownPullRequestList ? `${description}.` : `${description}; the preview above updates as you change them.`;
}

function getPaneBehaviourDescription(ownPullRequestList: boolean): string {
  const description = 'How the Pull Requests list refreshes';
  return ownPullRequestList ? `${description}.` : `${description} and how much of each PR it shows.`;
}

function getPRLayoutDescription(layout: PRLayout): string {
  return PR_LAYOUT_OPTIONS.find((option) => option.value === layout)?.description ?? '';
}

function clampPRCacheTTLInput(value: string): number {
  return Math.max(5, Math.min(1440, Number(value) || 120));
}

const AUTO_PRUNE_LABEL = 'Remove stale worktrees automatically';

export function SettingsContent({ animationEnabled, onAnimationToggle, animationLayers, onLayersChange, onConfigChanged, clustersEnabled = false, searchQuery = '' }: SettingsContentProps) {
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [loading, setLoading] = useState(false);

  // General tab state
  const [terminalEmulator, setTerminalEmulator] = useState('');
  const [refreshInterval, setRefreshInterval] = useState(30);
  const [clusterPollInterval, setClusterPollInterval] = useState(300);
  const [serverPort, setServerPort] = useState(8420);
  const [sessionSizeMB, setSessionSizeMB] = useState(2);
  const [copilotModel, setCopilotModel] = useState(DEFAULT_COPILOT_MODEL);
  // The agent CLI and Claude model are read straight from the saved config:
  // both are selects that persist on change, so there is no draft state.
  const agentCli = getAgentCli(config);
  const claudeModel = config?.claude?.model || DEFAULT_CLAUDE_MODEL;
  const copilotModels = useCopilotModels(agentCli === 'copilot');

  // Repositories tab state
  const [newScanRoot, setNewScanRoot] = useState('');
  const [scanningRoot, setScanningRoot] = useState(false);

  // Pull Requests tab state
  const [prDisplay, setPrDisplay] = useState<PRDisplayFields>(defaultPRDisplayFields);
  const [prLayout, setPrLayout] = useState<PRLayout>('current');

  // Pull Requests pane state
  const [prCacheTTL, setPrCacheTTL] = useState(120);
  const [prExpanded, setPrExpanded] = useState(false);
  const skin = useSkin();

  // Track initial values to avoid saving on load
  const initialLoadRef = useRef(true);
  const prevConfigRef = useRef<SettingsConfigSnapshot | null>(null);

  useLoadSettings({
    initialLoadRef,
    prevConfigRef,
    setLoading,
    setConfig,
    setTerminalEmulator,
    setRefreshInterval,
    setClusterPollInterval,
    setServerPort,
    setSessionSizeMB,
    setCopilotModel,
    setPrDisplay,
    setPrLayout,
    setPrCacheTTL,
    setPrExpanded,
  });

  const saveConfig = useCallback(async (partial: Partial<AppConfig>, options?: { showToast?: boolean }) => {
    try {
      const updated = await api.updateConfig(partial);
      setConfig(updated);
      if (options?.showToast ?? true) {
        toast.success('Settings updated');
      }
      onConfigChanged?.();
      return updated;
    } catch (err) {
      toast.error(`Failed to save: ${err instanceof Error ? err.message : 'Unknown error'}`);
      return null;
    }
  }, [onConfigChanged]);

  // Debounced saves for text inputs
  const debouncedTerminal = useDebounce(terminalEmulator, 800);
  const debouncedPort = useDebounce(serverPort, 800);

  useDebouncedConfigSaves({
    initialLoadRef,
    prevConfigRef,
    debouncedTerminal,
    debouncedPort,
    saveConfig,
  });

  // Immediate saves for slider/switch
  const handleRefreshIntervalChange = (value: number) => {
    setRefreshInterval(value);
    void saveConfig({ refresh_interval: value });
  };

  const handleClusterPollIntervalChange = (value: number) => {
    setClusterPollInterval(value);
    void saveConfig({ cluster_poll_interval: value });
  };

  const handleSessionSizeChange = (value: number) => {
    setSessionSizeMB(value);
    void saveConfig({ max_session_size_mb: value });
  };

  // The backend normalizes the submitted model (blank becomes the default, an
  // unknown id is mapped onto a supported one), so the field adopts what was
  // actually persisted instead of continuing to show the submitted text. A
  // failed save returns null and leaves the typed value in place.
  const handleCopilotModelCommit = useCallback((value: string) => {
    const trimmed = value.trim() || DEFAULT_COPILOT_MODEL;
    void saveConfig({ copilot: { model: trimmed } }).then((updated) => {
      if (!updated) return;
      const persisted = updated.copilot?.model || DEFAULT_COPILOT_MODEL;
      // Keep anything the user typed while the save was in flight.
      setCopilotModel((current) => (current === value ? persisted : current));
    });
  }, [saveConfig]);

  // Mirrors `arc scan <path>`: registers the root on the backend AND scans it
  // for repos in the same request, instead of only persisting scan_roots
  // (which previously left newly-added roots unscanned until the next manual
  // "Scan Now" — the UI looked like it did nothing on a fresh install).
  const addScanRootAndScan = useCallback(async (root: string) => {
    setScanningRoot(true);
    try {
      const result = await api.scan(root);
      const refreshed = await api.getConfig();
      setConfig(refreshed);
      toast.success(`Scan root added — found ${result.found} ${pluralize(result.found, 'repo')} (${result.added} new)`);
      onConfigChanged?.();
    } catch (err) {
      toast.error(`Failed to add scan root: ${err instanceof Error ? err.message : 'Unknown error'}`);
    } finally {
      setScanningRoot(false);
    }
  }, [onConfigChanged]);

  const handleAddScanRoot = () => {
    if (scanningRoot) return;
    const trimmed = newScanRoot.trim();
    if (!trimmed || !config) return;
    const existingRoots = config.scan_roots ?? [];
    if (existingRoots.includes(trimmed)) {
      toast.error('Scan root already exists');
      return;
    }
    setNewScanRoot('');
    void addScanRootAndScan(trimmed);
  };

  const handleRemoveScanRoot = (root: string) => {
    if (!config) return;
    const updated = (config.scan_roots ?? []).filter(r => r !== root);
    void saveConfig({ scan_roots: updated });
  };

  const handleRemoveRepo = (path: string) => {
    if (!config) return;
    const updated = config.repos.filter(r => r.path !== path);
    void saveConfig({ repos: updated });
  };

  const handleAnimationToggle = (checked: boolean) => {
    onAnimationToggle(checked);
  };

  const toggleLayer = (key: keyof AnimationLayers, value: boolean) => {
    onLayersChange({ ...animationLayers, [key]: value });
  };

  const handlePRFieldToggle = (key: keyof PRDisplayFields, value: boolean) => {
    const updated = { ...prDisplay, [key]: value };
    setPrDisplay(updated);
    void saveConfig({ pr_display: updated });
  };

  const sections = getSettingsSections();
  const rootRef = useRef<HTMLDivElement>(null);
  const searching = normalizeQuery(searchQuery) !== '';
  const matches = useSettingsSearch(rootRef, searchQuery);

  return (
    <SearchingContext.Provider value={searching}>
    <OpenSurfaces>
    <div ref={rootRef} className="flex flex-col h-full min-h-0 text-[var(--arc-text-primary)]">
      {renderSettingsBody(loading, (
        <Tabs defaultValue="general" orientation="vertical" className="flex-1 flex flex-row min-h-0">
            <div className={searching ? 'hidden' : 'contents'}>
              <ShellRail items={sections} aria-label="Settings sections" />
            </div>
            {/* Lays the sections out as one list while searching; otherwise it takes no box of its own. */}
            <div className={searching ? 'flex-1 min-w-0 min-h-0 overflow-y-auto [&_[data-setting-hidden]]:hidden!' : 'contents'}>

            {/* General Tab */}
            <SettingsPanel id="general" className="px-6 py-5 space-y-6">
              {/* Terminal Emulator */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
                <label htmlFor="settings-terminal-emulator" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <Terminal className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
                  Terminal Emulator
                </label>
                <input
                  id="settings-terminal-emulator"
                  type="text"
                  value={terminalEmulator}
                  onChange={(e) => setTerminalEmulator(e.target.value)}
                  placeholder="e.g. ghostty, kitty, alacritty"
                  className="w-full px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm"
                />
                <p className="text-xs text-[var(--arc-text-muted)]">The terminal emulator used when opening a repository</p>
              </Surface>

              {/* AI CLI + its model */}
              <AgentCliFields
                cli={agentCli}
                claudeModel={claudeModel}
                onCliChange={(cli) => { void saveConfig({ agent_cli: cli }); }}
                onClaudeModelChange={(model) => { void saveConfig({ claude: { model } }); }}
              />
              {agentCli === 'copilot' && (
                <CopilotModelField
                  value={copilotModel}
                  models={copilotModels}
                  onChange={setCopilotModel}
                  onCommit={handleCopilotModelCommit}
                />
              )}

              {/* Auto-Refresh Interval */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-3`}>
                <label htmlFor="settings-refresh-interval" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <Clock className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
                  Auto-Refresh Interval
                </label>
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <span className={`text-sm font-mono ${refreshInterval === 0 ? 'text-[var(--arc-text-muted)]' : 'text-[var(--arc-accent-cyan)]'}`}>
                      {formatRefreshInterval(refreshInterval)}
                    </span>
                  </div>
                  <input
                    id="settings-refresh-interval"
                    type="range"
                    min={0}
                    max={120}
                    step={5}
                    value={refreshInterval}
                    onChange={(e) => handleRefreshIntervalChange(Number(e.target.value))}
                    className="w-full h-1.5 rounded-full appearance-none cursor-pointer bg-[var(--arc-bg-surface)] accent-[var(--arc-accent-cyan)]
                      [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:w-4 [&::-webkit-slider-thumb]:h-4 [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-[var(--arc-accent-cyan)] [&::-webkit-slider-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-cyan)_40%,transparent)]
                      [&::-moz-range-thumb]:w-4 [&::-moz-range-thumb]:h-4 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:bg-[var(--arc-accent-cyan)] [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-cyan)_40%,transparent)]"
                  />
                  <div className="relative text-xs text-[var(--arc-text-muted)] h-4">
                    <span className="absolute left-0 -translate-x-0">Off</span>
                    <span className="absolute left-1/4 -translate-x-1/2">30m</span>
                    <span className="absolute left-1/2 -translate-x-1/2">1h</span>
                    <span className="absolute right-0 translate-x-0">2h</span>
                  </div>
                </div>
                <p className="text-xs text-[var(--arc-text-muted)]">How often to automatically fetch and fast-forward tracked repositories</p>
              </Surface>

              {/* Automatic worktree clean-up, run by the sync above */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between gap-4`}>
                <div>
                  <Label className="text-sm text-[var(--arc-text-primary)]">{AUTO_PRUNE_LABEL}</Label>
                  <p className="text-xs text-[var(--arc-text-muted)]">
                    After each auto-refresh and <code>arc sync</code>, remove landed and orphaned worktrees.
                    A removed worktree takes its git-ignored files (build output, a local <code>.env</code>) with it.
                  </p>
                </div>
                <Switch
                  aria-label={AUTO_PRUNE_LABEL}
                  checked={config?.worktree_auto_prune === true}
                  onCheckedChange={(checked) => { void saveConfig({ worktree_auto_prune: checked }); }}
                />
              </Surface>

              {/* Cluster Poll Interval — only while the optional clusters aspect is on */}
              {clustersEnabled && (
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-3`}>
                <label htmlFor="settings-cluster-poll-interval" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <Globe className="w-4 h-4 text-[var(--arc-accent-green)]" />
                  Cluster Poll Interval
                </label>
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <span className={`text-sm font-mono ${clusterPollInterval === 0 ? 'text-[var(--arc-text-muted)]' : 'text-[var(--arc-accent-green)]'}`}>
                      {formatClusterPollInterval(clusterPollInterval)}
                    </span>
                  </div>
                  <input
                    id="settings-cluster-poll-interval"
                    type="range"
                    min={0}
                    max={1800}
                    step={60}
                    value={clusterPollInterval}
                    onChange={(e) => handleClusterPollIntervalChange(Number(e.target.value))}
                    className="w-full h-1.5 rounded-full appearance-none cursor-pointer bg-[var(--arc-bg-surface)] accent-[var(--arc-accent-green)]
                      [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:w-4 [&::-webkit-slider-thumb]:h-4 [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-[var(--arc-accent-green)] [&::-webkit-slider-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-green)_40%,transparent)]
                      [&::-moz-range-thumb]:w-4 [&::-moz-range-thumb]:h-4 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:bg-[var(--arc-accent-green)] [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-green)_40%,transparent)]"
                  />
                  <div className="relative text-xs text-[var(--arc-text-muted)] h-4">
                    <span className="absolute left-0 -translate-x-0">Off</span>
                    <span className="absolute left-1/3 -translate-x-1/2">10m</span>
                    <span className="absolute left-2/3 -translate-x-1/2">20m</span>
                    <span className="absolute right-0 translate-x-0">30m</span>
                  </div>
                </div>
                <p className="text-xs text-[var(--arc-text-muted)]">How often to refresh cluster health, pods, and node data in the Cluster panel</p>
              </Surface>
              )}

              {/* Session History Size */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-3`}>
                <label htmlFor="settings-session-size" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <HardDrive className="w-4 h-4 text-[var(--arc-accent-purple)]" />
                  Session History Size
                </label>
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <span className={`text-sm font-mono ${sessionSizeMB === 0 ? 'text-[var(--arc-text-muted)]' : 'text-[var(--arc-accent-purple)]'}`}>
                      {sessionSizeMB === 0 ? 'Disabled' : `${sessionSizeMB} MB per repo`}
                    </span>
                  </div>
                  <input
                    id="settings-session-size"
                    type="range"
                    min={0}
                    max={10}
                    step={0.5}
                    value={sessionSizeMB}
                    onChange={(e) => handleSessionSizeChange(Number(e.target.value))}
                    className="w-full h-1.5 rounded-full appearance-none cursor-pointer bg-[var(--arc-bg-surface)] accent-[var(--arc-accent-purple)]
                      [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:w-4 [&::-webkit-slider-thumb]:h-4 [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-[var(--arc-accent-purple)] [&::-webkit-slider-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-purple)_40%,transparent)]
                      [&::-moz-range-thumb]:w-4 [&::-moz-range-thumb]:h-4 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:bg-[var(--arc-accent-purple)] [&::-moz-range-thumb]:border-0 [&::-moz-range-thumb]:shadow-[0_0_8px_color-mix(in_srgb,var(--arc-accent-purple)_40%,transparent)]"
                  />
                  <div className="relative text-xs text-[var(--arc-text-muted)] h-4">
                    <span className="absolute left-0 -translate-x-0">Off</span>
                    <span className="absolute left-1/4 -translate-x-1/2">2.5</span>
                    <span className="absolute left-1/2 -translate-x-1/2">5</span>
                    <span className="absolute right-0 translate-x-0">10 MB</span>
                  </div>
                </div>
                <p className="text-xs text-[var(--arc-text-muted)]">Max persisted terminal/golem output per repo. Set to 0 to disable session persistence.</p>
              </Surface>

              {/* Server Port */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
                <label htmlFor="settings-server-port" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <Monitor className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
                  Server Port
                </label>
                <input
                  id="settings-server-port"
                  type="number"
                  value={serverPort}
                  onChange={(e) => setServerPort(Number(e.target.value))}
                  min={1024}
                  max={65_535}
                  className="w-32 px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm font-mono"
                />
                <div className="flex items-start gap-2 mt-2 p-2.5 rounded-md bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/20">
                  <AlertTriangle className="w-4 h-4 text-[var(--arc-accent-gold)] shrink-0 mt-0.5" />
                  <p className="text-xs text-[var(--arc-accent-gold)]/80">Changing the port requires restarting the server to take effect</p>
                </div>
              </Surface>
            </SettingsPanel>

            {/* Repositories Tab */}
            <SettingsPanel id="repositories" className="px-6 py-5">
              {/* A column as tall as the tab, so the tracked list takes whatever
                  height the scan roots leave instead of a fixed box. */}
              <div className="flex h-full flex-col gap-6">
              {/* Scan Roots */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-3 shrink-0`}>
                <label htmlFor="settings-new-scan-root" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                  <FolderOpen className="w-4 h-4 text-[var(--arc-accent-blue)]" />
                  Scan Roots
                </label>
                <p className="text-xs text-[var(--arc-text-muted)]">Directories to scan for git repositories</p>
                <div className="flex gap-2">
                  <input
                    id="settings-new-scan-root"
                    type="text"
                    value={newScanRoot}
                    onChange={(e) => setNewScanRoot(e.target.value)}
                    onKeyDown={(e) => invokeOnEnter(e, handleAddScanRoot)}
                    placeholder="/home/user/projects"
                    className="flex-1 px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-blue)] focus:ring-1 focus:ring-[var(--arc-accent-blue)]/30 transition-colors text-sm"
                  />
                  <button
                    onClick={handleAddScanRoot}
                    disabled={!newScanRoot.trim() || scanningRoot}
                    className="flex items-center gap-1.5 px-3 py-2 rounded-md bg-[var(--arc-accent-blue)]/15 text-[var(--arc-accent-blue)] hover:bg-[var(--arc-accent-blue)]/25 disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-sm font-medium"
                  >
                    {scanningRoot ? <LoaderCircle className="w-4 h-4 animate-spin" /> : <Plus className="w-4 h-4" />}
                    Add
                  </button>
                </div>
                {renderScanRoots(config, handleRemoveScanRoot)}
              </Surface>

              {/* Tracked Repositories */}
              <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex flex-1 min-h-64 flex-col gap-3`}>
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                    <FolderOpen className="w-4 h-4 text-[var(--arc-accent-blue)]" />
                    Tracked Repositories
                  </span>
                  <span className="text-xs text-[var(--arc-text-muted)] font-mono">{getRepositoryCount(config)} repositories</span>
                </div>
                <p className="text-xs text-[var(--arc-text-muted)]">Repositories being monitored by Arcanum</p>
                {renderTrackedRepos(config, handleRemoveRepo)}
              </Surface>
              </div>
            </SettingsPanel>

            {/* Appearance Tab */}
            <SettingsPanel id="appearance" className="px-6 pt-0 pb-5 space-y-5">
              {/* Always-visible live preview, pinned to the top while scrolling */}
              <div {...searchable()} className={`${searching ? '' : 'sticky top-0 z-10'} -mx-6 px-6 pt-5 pb-3 bg-[var(--arc-bg-deep)] border-b border-[var(--arc-border)]`}>
                <AppearancePreview />
              </div>

              {/* Theme Selector */}
              <CollapsibleSection title="Theme" icon={<SwatchBook className="w-4 h-4 text-[var(--arc-accent-cyan)]" />} storageKey="arcanum-appearance-section-theme">
                <ThemePicker />
              </CollapsibleSection>

              {/* Font Configuration */}
              <CollapsibleSection title="Fonts" icon={<Type className="w-4 h-4 text-[var(--arc-accent-blue)]" />} storageKey="arcanum-appearance-section-fonts">
                <FontSettings />
              </CollapsibleSection>

              {/* Layout (sidebar icon size + workspace width) */}
              <CollapsibleSection title="Layout" icon={<PanelLeft className="w-4 h-4 text-[var(--arc-accent-gold)]" />} storageKey="arcanum-appearance-section-layout">
                <LayoutSettings />
              </CollapsibleSection>

              {/* Style (skin and repository cards) */}
              <CollapsibleSection title={SKIN_LABEL} icon={<Tag className="w-4 h-4 text-[var(--arc-accent-purple)]" />} storageKey="arcanum-appearance-section-repo-cards">
                <RepoCardSettings />
              </CollapsibleSection>

              {/* Background Animation */}
              <CollapsibleSection title="Background Animation" icon={<Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />} storageKey="arcanum-appearance-section-animation">
              {/* Master Animation Toggle */}
              <Surface as="div" {...searchable()} className={`flex items-center justify-between ${TILE_PANEL_CLASS}`}>
                <div className="space-y-1">
                  <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                    <Sparkles className="w-4 h-4 text-[var(--arc-accent-purple)]" />
                    Background Animation
                  </span>
                  <p className="text-xs text-[var(--arc-text-muted)]">Arcane Network — floating glyphs, constellation lines, and energy orbs</p>
                </div>
                <Switch
                  checked={animationEnabled}
                  onCheckedChange={handleAnimationToggle}
                  className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)]"
                />
              </Surface>


              {/* Layer Toggles */}
              <div {...searchGroup('Layers')} className={`space-y-3 transition-opacity ${getDimmedClass(animationEnabled)}`}>
                <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider">Layers</p>

                <BackgroundGlyphsControl />

                <LayerToggle
                  icon={<Hexagon className="w-3.5 h-3.5" />}
                  label="Glyphs"
                  description="Geometric shapes that drift and pulse"
                  checked={animationLayers.glyphs}
                  onChange={(v) => toggleLayer('glyphs', v)}
                  color="var(--arc-accent-cyan)"
                />
                <LayerToggle
                  icon={<Star className="w-3.5 h-3.5" />}
                  label="Constellation Lines"
                  description="Shimmering connections between nearby glyphs"
                  checked={animationLayers.connections}
                  onChange={(v) => toggleLayer('connections', v)}
                  disabled={!animationLayers.glyphs}
                  color="var(--arc-accent-blue)"
                />
                <LayerToggle
                  icon={<Wind className="w-3.5 h-3.5" />}
                  label="Dust Motes"
                  description="Tiny particles with trails, attracted to glyphs"
                  checked={animationLayers.dustMotes}
                  onChange={(v) => toggleLayer('dustMotes', v)}
                  color="var(--arc-accent-purple)"
                />
                <LayerToggle
                  icon={<Gem className="w-3.5 h-3.5" />}
                  label="Plugin Sigils"
                  description="Persistent glyphs representing installed runes, aspects & cantrips"
                  checked={animationLayers.pluginGlyphs}
                  onChange={(v) => toggleLayer('pluginGlyphs', v)}
                  color="var(--arc-accent-gold)"
                />
                <LayerToggle
                  icon={<Orbit className="w-3.5 h-3.5" />}
                  label="Energy Orbs"
                  description="Glowing spheres traveling between glyphs"
                  checked={animationLayers.orbs}
                  onChange={(v) => toggleLayer('orbs', v)}
                  disabled={isEnergyOrbsDisabled(animationLayers)}
                  color="var(--arc-accent-cyan)"
                />

                {/* Arrival Effects (nested under orbs) */}
                <div {...searchGroup('Arrival Effects')} className={`ml-6 space-y-2 transition-opacity ${getDimmedClass(areArrivalEffectsEnabled(animationLayers))}`}>
                  <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider">Arrival Effects</p>
                  <LayerToggle
                    icon={<Star className="w-3.5 h-3.5" />}
                    label="Constellation Flare"
                    description="Flash neighboring glyphs with an expanding ripple"
                    checked={animationLayers.constellationFlare}
                    onChange={(v) => toggleLayer('constellationFlare', v)}
                    color="var(--arc-accent-cyan)"
                    compact
                  />
                  <LayerToggle
                    icon={<Sparkles className="w-3.5 h-3.5" />}
                    label="Glyph Ignition"
                    description="Target glyph fills solid and scales up"
                    checked={animationLayers.glyphIgnition}
                    onChange={(v) => toggleLayer('glyphIgnition', v)}
                    color="var(--arc-accent-gold)"
                    compact
                  />
                  <LayerToggle
                    icon={<Zap className="w-3.5 h-3.5" />}
                    label="Chain Lightning"
                    description="Jagged arcs jump to nearby glyphs"
                    checked={animationLayers.chainLightning}
                    onChange={(v) => toggleLayer('chainLightning', v)}
                    color="var(--arc-accent-blue)"
                    compact
                  />
                  <LayerToggle
                    icon={<Hexagon className="w-3.5 h-3.5" />}
                    label="Phase Shift"
                    description="Destination glyph morphs into a different shape"
                    checked={animationLayers.phaseShift}
                    onChange={(v) => toggleLayer('phaseShift', v)}
                    color="var(--arc-accent-purple)"
                    compact
                  />
                  <LayerToggle
                    icon={<Wind className="w-3.5 h-3.5" />}
                    label="Soul Split"
                    description="Curved tendrils flow outward from impact"
                    checked={animationLayers.soulSplit}
                    onChange={(v) => toggleLayer('soulSplit', v)}
                    color="var(--arc-accent-green)"
                    compact
                  />
                </div>
              </div>
              </CollapsibleSection>
            </SettingsPanel>

            {/* Pull Requests Tab */}
            <SettingsPanel id="pull-requests" className="px-6 py-5 space-y-6">
              {!skin.ownPullRequestList && (
                <section {...searchable()} className="space-y-4">
                  <div className="space-y-1">
                    <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">List Layout</h3>
                    <p className="text-xs text-[var(--arc-text-muted)]">Choose how pull requests are arranged in the list. Display field toggles below apply to every layout.</p>
                  </div>
                  <SegmentedControl
                    ariaLabel="Pull request list layout"
                    value={prLayout}
                    options={PR_LAYOUT_OPTIONS.map(({ value, label }) => ({ value, label }))}
                    onChange={(value) => {
                      setPrLayout(value);
                      void saveConfig({ pr_layout: value });
                    }}
                  />
                  <p className="text-xs text-[var(--arc-text-muted)]">
                    {getPRLayoutDescription(prLayout)}
                  </p>
                  <PRLayoutPreview layout={prLayout} fields={prDisplay} expanded={prExpanded} />
                </section>
              )}

              <section {...searchGroup(DISPLAY_FIELDS_TITLE)} className="space-y-4">
                <div className="space-y-1">
                  <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{DISPLAY_FIELDS_TITLE}</h3>
                  <p className="text-xs text-[var(--arc-text-muted)]">{getDisplayFieldsDescription(skin.ownPullRequestList)}</p>
                </div>
                <div className="space-y-3">
                  <PRFieldToggle
                    label="Review Decision"
                    description="Approved, Changes Requested, or Review Required"
                    checked={prDisplay.review_decision}
                    onChange={(v) => handlePRFieldToggle('review_decision', v)}
                    color="var(--arc-accent-green)"
                  />
                  <PRFieldToggle
                    label="CI Status"
                    description="Pass, fail, or pending indicator dot"
                    checked={prDisplay.ci_status}
                    onChange={(v) => handlePRFieldToggle('ci_status', v)}
                    color="var(--arc-accent-cyan)"
                  />
                  <PRFieldToggle
                    label="Diff Stats"
                    description="Lines added and removed (+42 −18)"
                    checked={prDisplay.diff_stats}
                    onChange={(v) => handlePRFieldToggle('diff_stats', v)}
                    color="var(--arc-accent-blue)"
                  />
                  <PRFieldToggle
                    label="Age"
                    description="Time since the PR was opened (3d ago)"
                    checked={prDisplay.age}
                    onChange={(v) => handlePRFieldToggle('age', v)}
                    color="var(--arc-accent-purple)"
                  />
                  <PRFieldToggle
                    label="Target Branch"
                    description="The base branch the PR merges into (→ main)"
                    checked={prDisplay.target_branch}
                    onChange={(v) => handlePRFieldToggle('target_branch', v)}
                    color="var(--arc-accent-gold)"
                  />
                  <PRFieldToggle
                    label="Draft Status"
                    description="Shows 'Draft' label for draft PRs"
                    checked={prDisplay.draft}
                    onChange={(v) => handlePRFieldToggle('draft', v)}
                    color="var(--arc-text-muted)"
                  />
                </div>
              </section>

              <section {...searchGroup(PANE_BEHAVIOUR_TITLE)} className="space-y-4">
                <div className="space-y-1">
                  <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{PANE_BEHAVIOUR_TITLE}</h3>
                  <p className="text-xs text-[var(--arc-text-muted)]">{getPaneBehaviourDescription(skin.ownPullRequestList)}</p>
                </div>

                <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
                  <Label className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
                    <Clock className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
                    Auto-refresh interval
                  </Label>
                  <p className="text-xs text-[var(--arc-text-muted)]">How long to cache PR data before automatically refreshing in the background (minutes).</p>
                  <div className="flex items-center gap-3">
                    <Input
                      type="number"
                      min={5}
                      max={1440}
                      value={prCacheTTL}
                      onChange={(e) => {
                        const val = clampPRCacheTTLInput(e.target.value);
                        setPrCacheTTL(val);
                        void saveConfig({ pr_cache_ttl_minutes: val });
                      }}
                      className="w-24 bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] h-8 text-sm"
                    />
                    <span className="text-xs text-[var(--arc-text-muted)]">minutes (default: 120)</span>
                  </div>
                </Surface>

                {!skin.ownPullRequestList && (
                  <PRFieldToggle
                    label="Expanded view"
                    description="Show the first lines of the PR description below the title"
                    checked={prExpanded}
                    onChange={(v) => {
                      setPrExpanded(v);
                      void saveConfig({ pr_expanded_view: v });
                    }}
                    color="var(--arc-accent-purple)"
                  />
                )}
              </section>
            </SettingsPanel>

            <SettingsPanel id="updates" className="px-6 py-5 space-y-6">
              <UpdatesSettings config={config} onSaveConfig={saveConfig} />
            </SettingsPanel>

            {/* Notifications Tab */}
            <SettingsPanel id="notifications" className="px-6 py-5 space-y-6">
              <NotificationSettings />
            </SettingsPanel>
            </div>
          </Tabs>
        ))}
      {searching && !loading && matches === 0 && (
        <p role="status" className="flex-1 py-16 text-center text-sm text-[var(--arc-text-muted)]">
          No settings match &ldquo;{searchQuery.trim()}&rdquo;
        </p>
      )}
    </div>
    </OpenSurfaces>
    </SearchingContext.Provider>
  );
}

/** How long the "Updated" message stays readable before the first version check. */
const RELOAD_DELAY_MS = 2000;
const RELOAD_RETRY_MS = 1000;
/** About a minute of waiting for the restarted server before reloading regardless. */
const RELOAD_MAX_CHECKS = 60;

function withoutVersionPrefix(version: string): string {
  return version.trim().replace(/^v/, '');
}

/** Whether the server answering now runs `version`; false while it is restarting. */
async function serverRunsVersion(version: string): Promise<boolean> {
  try {
    const { version: running } = await api.getVersion();
    return withoutVersionPrefix(running) === withoutVersionPrefix(version);
  } catch {
    return false;
  }
}

function UpdatesSettings({
  config,
  onSaveConfig,
}: Readonly<{
  config: AppConfig | null;
  onSaveConfig: (partial: Partial<AppConfig>, options?: { showToast?: boolean }) => Promise<AppConfig | null>;
}>) {
  const [autoUpdate, setAutoUpdate] = useState(config?.auto_update !== false);
  const [autoReload, setAutoReload] = useState(isAutoReloadEnabled);
  const [updating, setUpdating] = useState(false);
  const [updateResult, setUpdateResult] = useState<string | null>(null);

  useEffect(() => {
    setAutoUpdate(config?.auto_update !== false);
  }, [config]);

  const handleAutoReloadToggle = (enabled: boolean) => {
    setAutoReload(enabled);
    setAutoReloadEnabled(enabled);
  };

  const handleAutoUpdateToggle = async (enabled: boolean) => {
    const previousValue = autoUpdate;
    setAutoUpdate(enabled);
    const updated = await onSaveConfig({ auto_update: enabled });
    if (!updated) {
      setAutoUpdate(previousValue);
    }
  };

  // The reload is deferred so the success message is readable, which means the timer
  // can outlive the component (navigating away, or a test unmounting). Left dangling it
  // fires into a torn-down document; under jsdom that surfaces as an unhandled
  // "Not implemented: navigation" attributed to whichever suite happens to be running.
  //
  // `handleForceUpdate` is re-entrant — its `finally` re-enables the button while this
  // timer is still pending — so scheduling must also clear any timer already in flight.
  // Tracking only the most recent one would strand its predecessor past unmount.
  const reloadTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Bumped whenever the pending reload is cancelled, so a version check that is
  // still in flight cannot schedule another timer afterwards.
  const reloadGeneration = useRef(0);
  const clearReloadTimer = useCallback(() => {
    reloadGeneration.current += 1;
    if (reloadTimer.current !== null) {
      clearTimeout(reloadTimer.current);
      reloadTimer.current = null;
    }
  }, []);
  useEffect(() => clearReloadTimer, [clearReloadTimer]);

  // The server keeps serving the old interface until it has restarted on the new
  // binary, so the reload waits until it reports the new version, or gives up
  // waiting and reloads anyway.
  const scheduleReload = useCallback((version: string) => {
    clearReloadTimer();
    const generation = reloadGeneration.current;
    const check = async (attempt: number) => {
      const ready = await serverRunsVersion(version);
      if (generation !== reloadGeneration.current) return;
      if (ready || attempt >= RELOAD_MAX_CHECKS) {
        globalThis.location.reload();
        return;
      }
      reloadTimer.current = setTimeout(() => void check(attempt + 1), RELOAD_RETRY_MS);
    };
    reloadTimer.current = setTimeout(() => void check(1), RELOAD_DELAY_MS);
  }, [clearReloadTimer]);

  const handleForceUpdate = async () => {
    setUpdating(true);
    setUpdateResult(null);

    try {
      const result = await api.forceUpdate();
      if (result.status === 'updated') {
        setUpdateResult(`Updated to ${result.version}. Reloading...`);
        toast.success(`Updated to ${result.version}`);
        scheduleReload(result.version);
      } else {
        setUpdateResult('Already up to date.');
        toast.info('Already up to date');
      }
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Update failed';
      setUpdateResult(message);
      toast.error(message);
    } finally {
      setUpdating(false);
    }
  };

  return (
    <div {...searchGroup(SOFTWARE_UPDATES_TITLE)} className="space-y-6">
      <div className="space-y-1">
        <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{SOFTWARE_UPDATES_TITLE}</h3>
        <p className="text-xs text-[var(--arc-text-muted)]">Configure how Arcanum checks for and applies updates.</p>
      </div>

      <div className="space-y-4">
        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Auto-update</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">Automatically check for and install updates</p>
          </div>
          <Switch checked={autoUpdate} onCheckedChange={handleAutoUpdateToggle} />
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Auto-reload after update</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">Reload the dashboard automatically when a safe moment allows, instead of prompting</p>
          </div>
          <Switch checked={autoReload} onCheckedChange={handleAutoReloadToggle} />
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Check frequency</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">How often the daemon checks for new versions</p>
          </div>
          <span className="text-sm text-[var(--arc-text-secondary)]">Every 24 hours</span>
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
          <div className="flex items-center justify-between gap-4">
            <div>
              <Label className="text-sm text-[var(--arc-text-primary)]">Manual update</Label>
              <p className="text-xs text-[var(--arc-text-muted)]">Check for updates and install immediately</p>
            </div>
            <Button
              onClick={handleForceUpdate}
              disabled={updating}
              className="border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]"
            >
              {updating ? <LoaderCircle className="w-4 h-4 animate-spin mr-1.5" /> : <Download className="w-4 h-4 mr-1.5" />}
              {updating ? 'Checking...' : 'Check for Updates'}
            </Button>
          </div>
          {updateResult && (
            <p className="text-xs text-[var(--arc-text-muted)]">{updateResult}</p>
          )}
        </Surface>
      </div>
    </div>
  );
}

function FontGroupRow({
  group,
  label,
  description,
  fontId,
  size,
  sample,
  onFontChange,
  onSizeChange,
}: Readonly<{
  group: FontGroup;
  label: string;
  description: string;
  fontId: string;
  size: number;
  sample: string;
  onFontChange: (id: string) => void;
  onSizeChange: (size: number) => void;
}>) {
  const limits = SIZE_LIMITS[group];
  const previewStack = resolveFontStack(group, fontId);
  const stepSize = (delta: number) => onSizeChange(clampFontSize(group, size + delta));

  return (
    <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
      <div className="space-y-0.5">
        <p className="text-sm font-medium text-[var(--arc-text-secondary)]">{label}</p>
        <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>
      </div>

      <div className="flex items-center gap-2">
        <Select value={fontId} onValueChange={onFontChange}>
          <SelectTrigger className="flex-1" size="sm">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FONT_GROUPS[group].map((f) => (
              <SelectItem key={f.id} value={f.id} style={{ fontFamily: f.stack }}>
                {f.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <div className="flex items-center gap-1">
          <button
            type="button"
            aria-label={`Decrease ${label} size`}
            onClick={() => stepSize(-1)}
            disabled={size <= limits.min}
            className="p-1.5 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            <Minus className="w-3.5 h-3.5" />
          </button>
          <span className="w-12 text-center text-sm font-mono text-[var(--arc-accent-cyan)] tabular-nums">{size}px</span>
          <button
            type="button"
            aria-label={`Increase ${label} size`}
            onClick={() => stepSize(1)}
            disabled={size >= limits.max}
            className="p-1.5 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 disabled:cursor-not-allowed transition-colors"
          >
            <Plus className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      <div
        {...SEARCH_SKIP}
        className="px-3 py-2 rounded-md bg-[var(--arc-bg-deep)] border border-[var(--arc-border)]/40 text-[var(--arc-text-primary)] truncate"
        style={{ fontFamily: previewStack, fontSize: `${size}px` }}
      >
        {sample}
      </div>
    </Surface>
  );
}

function FontSettings() {
  const { appearance, setAppearance, resetFonts } = useAppearance();
  const { cardStyle } = useSkin();

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
          <Type className="w-3.5 h-3.5" />
          Fonts
        </p>
        <button
          type="button"
          onClick={resetFonts}
          className="flex items-center gap-1 text-[10px] text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors"
        >
          <RotateCcw className="w-3 h-3" />
          Reset
        </button>
      </div>

      <FontGroupRow
        group="ui"
        label="Interface"
        description="General UI text — labels, buttons, panels"
        fontId={appearance.uiFont}
        size={appearance.uiFontSize}
        sample="The quick brown fox jumps over the lazy dog"
        onFontChange={(id) => setAppearance({ uiFont: id })}
        onSizeChange={(s) => setAppearance({ uiFontSize: s })}
      />
      <FontGroupRow
        group="code"
        label="Code & Output"
        description="Monospace log and command output panes"
        fontId={appearance.codeFont}
        size={appearance.codeFontSize}
        sample="const sum = (a, b) => a + b; // 0123456789"
        onFontChange={(id) => setAppearance({ codeFont: id })}
        onSizeChange={(s) => setAppearance({ codeFontSize: s })}
      />
      <FontGroupRow
        group="terminal"
        label="Terminal"
        description="The integrated terminal emulator"
        fontId={appearance.terminalFont}
        size={appearance.terminalFontSize}
        sample="$ git status --short | grep '^??'"
        onFontChange={(id) => setAppearance({ terminalFont: id })}
        onSizeChange={(s) => setAppearance({ terminalFontSize: s })}
      />
      {cardStyle === 'tarot' && (
        <FontGroupRow
          group="card"
          label="Card title"
          description="Name, label and numerals on Tarot repository cards. The size sets the name; the label scales with it."
          fontId={appearance.cardFont}
          size={appearance.cardFontSize}
          sample="arcanum · The Still · XIV"
          onFontChange={(id) => setAppearance({ cardFont: id })}
          onSizeChange={(s) => setAppearance({ cardFontSize: s })}
        />
      )}
    </div>
  );
}

const BACKGROUND_GLYPH_OPTIONS: { value: BackgroundGlyphs; label: string }[] = [
  { value: 'auto', label: 'Match cards' },
  { value: 'classic', label: 'Classic' },
  { value: 'arcane', label: 'Arcane' },
];

/** Picks the glyph set the animated background draws. */
function BackgroundGlyphsControl() {
  const { appearance, setAppearance } = useAppearance();
  return (
    <div {...searchable()} className="flex flex-wrap items-center justify-between gap-3">
      <div className="space-y-0.5">
        <p className="text-sm text-[var(--arc-text-secondary)]">Glyph set</p>
        <p className="text-xs text-[var(--arc-text-muted)]">Classic draws plain shapes and round orbs. Arcane draws ringed sigils and small travelling symbols at the same size, glow and colours. Match cards uses Arcane with Tarot cards.</p>
      </div>
      <SegmentedControl
        ariaLabel="Background glyph set"
        value={appearance.backgroundGlyphs}
        options={BACKGROUND_GLYPH_OPTIONS}
        onChange={(backgroundGlyphs) => setAppearance({ backgroundGlyphs })}
      />
    </div>
  );
}

const SIDEBAR_ICON_OPTIONS: { value: SidebarIconSize; label: string }[] = [
  { value: 'small', label: 'Small' },
  { value: 'medium', label: 'Medium' },
  { value: 'large', label: 'Large' },
];

const WORKSPACE_WIDTH_OPTIONS: { value: WorkspaceWidth; label: string }[] = [
  { value: 'compact', label: 'Compact' },
  { value: 'comfortable', label: 'Comfortable' },
  { value: 'wide', label: 'Wide' },
  { value: 'extra-wide', label: 'Extra Wide' },
];

const PR_LAYOUT_OPTIONS: { value: PRLayout; label: string; description: string }[] = [
  { value: 'current', label: 'Current', description: "Today's layout — all metadata in one compact pill." },
  { value: 'a', label: 'Refined List', description: 'Same density, fixed hierarchy. A labeled CI pill leads each metadata row.' },
  { value: 'b', label: 'Cards', description: 'Each PR is a card with a CI-colored accent and breathing room. Lower density.' },
  { value: 'c', label: 'Status Grid', description: 'Aligned columns so a whole column of CI statuses can be scanned at a glance.' },
];

function SegmentedControl<T extends string>({
  value,
  options,
  onChange,
  ariaLabel,
}: Readonly<{
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
  ariaLabel: string;
}>) {
  return (
    <fieldset aria-label={ariaLabel} className="flex min-w-0 items-center gap-1 rounded-lg bg-[var(--arc-bg-deep)] border border-[var(--arc-border)]/50 p-1">
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className={`flex-1 px-3 py-1.5 rounded-md text-xs font-medium transition-colors ${
              active
                ? 'bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] ring-1 ring-[var(--arc-accent-cyan)]/40'
                : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'
            }`}
          >
            {opt.label}
          </button>
        );
      })}
    </fieldset>
  );
}

/**
 * Layout controls in the Appearance tab: floating-sidebar icon scale and the
 * content panel's width preset. Both persist through {@link useAppearance} (the
 * shared appearance store) and apply live via CSS custom properties.
 */
function LayoutSettings() {
  const { appearance, setAppearance } = useAppearance();

  return (
    <div className="space-y-3">
      <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
        <PanelLeft className="w-3.5 h-3.5" />
        Layout
      </p>

      <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <PanelLeft className="w-3.5 h-3.5 text-[var(--arc-accent-cyan)]" />
            Sidebar Icon Size
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Scale the icons in the floating sidebar dock</p>
        </div>
        <SegmentedControl
          ariaLabel="Sidebar icon size"
          value={appearance.sidebarIconSize}
          options={SIDEBAR_ICON_OPTIONS}
          onChange={(sidebarIconSize) => setAppearance({ sidebarIconSize })}
        />
      </Surface>

      <Surface as="div" {...searchable()} className={`space-y-2 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <RectangleHorizontal className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
            Workspace Width
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">How wide the centered content panel floats. It stays capped with balanced gutters on wide and 4K displays rather than filling the screen; wider presets simply raise the cap.</p>
        </div>
        <SegmentedControl
          ariaLabel="Workspace width"
          value={appearance.workspaceWidth}
          options={WORKSPACE_WIDTH_OPTIONS}
          onChange={(workspaceWidth) => setAppearance({ workspaceWidth })}
        />
      </Surface>

      <Surface as="div" {...searchable()} className={`flex items-center justify-between gap-3 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <Rows3 className="w-3.5 h-3.5 text-[var(--arc-accent-green)]" />
            Compact density
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Tighter spacing in lists &amp; grids</p>
        </div>
        <Switch
          aria-label="Compact density"
          checked={appearance.density === 'compact'}
          onCheckedChange={(checked) => setAppearance({ density: checked ? 'compact' : 'comfortable' })}
          className="data-[state=checked]:bg-[var(--arc-accent-green)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </Surface>
    </div>
  );
}

const SKIN_LABEL = 'Style';

/** Repository-card display options in the Appearance tab. */
function RepoCardSettings() {
  const { appearance, setAppearance } = useAppearance();
  const skin = useSkin();

  return (
    <div className="space-y-3">
      <Surface as="div" {...searchable()} className={TILE_PANEL_CLASS}>
        <SkinPicker
          ariaLabel={SKIN_LABEL}
          selected={appearance.skin}
          onSelect={(value) => setAppearance({ skin: value })}
        />
      </Surface>

      {skin.cardStyle === 'tarot' && <CardLabelSettings />}

      <Surface as="div" {...searchable()} className={`flex items-center justify-between gap-3 ${TILE_PANEL_CLASS}`}>
        <div className="space-y-0.5">
          <p className="text-sm font-medium text-[var(--arc-text-secondary)] flex items-center gap-1.5">
            <Tag className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
            Show version
          </p>
          <p className="text-xs text-[var(--arc-text-muted)]">Display the resolved repo version (from version.yaml, falling back to <code>gol repo-version</code>) on each card</p>
        </div>
        <Switch
          aria-label="Show repo version on cards"
          checked={appearance.showVersion}
          onCheckedChange={(showVersion) => setAppearance({ showVersion })}
          className="data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)]"
        />
      </Surface>
    </div>
  );
}

function ThemePicker() {
  const { themeId, setThemeId } = useTheme();
  return (
    <div {...searchable()} className="space-y-3">
      <p className="text-xs font-medium text-[var(--arc-text-muted)] uppercase tracking-wider flex items-center gap-1.5">
        <SwatchBook className="w-3.5 h-3.5" />
        Theme
      </p>
      <div className="grid grid-cols-3 gap-2">
        {THEME_IDS.map((id) => {
          const t = THEMES[id];
          const active = themeId === id;
          const swatches = [t.accentBlue, t.accentCyan, t.accentPurple, t.accentGreen, t.accentGold];
          return (
            <button
              key={id}
              onClick={() => setThemeId(id)}
              className={`p-3 rounded-lg border text-left transition-all ${
                active
                  ? 'bg-[var(--arc-accent-blue)]/10 border-[var(--arc-accent-blue)]/60 ring-1 ring-[var(--arc-accent-blue)]/30'
                  : 'bg-[var(--arc-bg-surface)]/60 border-[var(--arc-border)]/30 hover:border-[var(--arc-border)]'
              }`}
            >
              <span className={`text-xs font-medium ${active ? 'text-[var(--arc-accent-blue)]' : 'text-[var(--arc-text-secondary)]'}`}>
                {t.label}
              </span>
              <p className="text-[10px] text-[var(--arc-text-muted)] mt-0.5 leading-tight">{t.description}</p>
              <div className="flex gap-1 mt-2">
                {swatches.map((color) => (
                  <span
                    key={color}
                    className="w-4 h-4 rounded-full border border-black/20"
                    style={{ backgroundColor: color }}
                  />
                ))}
              </div>
            </button>
          );
        })}
      </div>
    </div>
  );
}

function LayerToggle({ icon, label, description, checked, onChange, disabled, color, compact }: Readonly<{
  icon: React.ReactNode;
  label: string;
  description: string;
  checked: boolean;
  onChange: (value: boolean) => void;
  disabled?: boolean;
  color: string;
  compact?: boolean;
}>) {
  return (
    <Surface as="div" {...searchable(compact ? description : '')} className={`flex items-center justify-between ${compact ? 'px-3 py-2' : 'p-3'} rounded-md bg-[var(--arc-bg-surface)]/60 border-[var(--arc-border)]/30 ${disabled ? 'opacity-40' : ''}`}>
      <div className="space-y-0.5 mr-3">
        <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <span style={{ color }}>{icon}</span>
          {label}
        </span>
        {!compact && <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>}
      </div>
      <Switch
        checked={checked}
        onCheckedChange={onChange}
        disabled={disabled}
        className="data-[state=checked]:bg-[var(--arc-accent-blue)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </Surface>
  );
}

function PRFieldToggle({ label, description, checked, onChange, color }: Readonly<{
  label: string;
  description: string;
  checked: boolean;
  onChange: (value: boolean) => void;
  color: string;
}>) {
  return (
    <Surface as="div" {...searchable()} className={`flex items-center justify-between ${BLOCK_PANEL_CLASS}`}>
      <div className="space-y-0.5 mr-3">
        <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <span className="w-2 h-2 rounded-full shrink-0" style={{ backgroundColor: color }} />
          {label}
        </span>
        <p className="text-xs text-[var(--arc-text-muted)]">{description}</p>
      </div>
      <Switch
        checked={checked}
        onCheckedChange={onChange}
        className="data-[state=checked]:bg-[var(--arc-accent-blue)] data-[state=unchecked]:bg-[var(--arc-border)] shrink-0"
      />
    </Surface>
  );
}

const PREVIEW_REPO = 'arcanum/observatory';
const PREVIEW_PR_BASE: Pick<SearchPRInfo, 'state' | 'url' | 'baseBranch' | 'repoFullName' | 'labels' | 'role' | 'isTracked'> = {
  state: 'OPEN',
  url: '',
  baseBranch: 'main',
  repoFullName: PREVIEW_REPO,
  labels: [],
  role: 'reviewer',
  isTracked: true,
};

/** Sample pull requests covering every state a display field can show. */
export const PREVIEW_PRS: SearchPRInfo[] = [
  {
    ...PREVIEW_PR_BASE,
    number: 42,
    title: 'feat: chart the constellation of tracked repositories',
    reviewDecision: 'APPROVED',
    checkStatus: 'pass',
    headBranch: 'feat/constellation',
    isDraft: false,
    createdAt: new Date(Date.now() - 3 * 24 * 60 * 60 * 1000).toISOString(),
    additions: 42,
    deletions: 18,
    author: 'astrolabe',
    bodySnippet: 'Plots every tracked repository by last activity, so stale ones drift to the edge of the chart.',
  },
  {
    ...PREVIEW_PR_BASE,
    number: 41,
    title: 'fix: keep the sync queue from stalling on a locked index',
    reviewDecision: 'CHANGES_REQUESTED',
    checkStatus: 'fail',
    headBranch: 'fix/sync-queue',
    isDraft: true,
    createdAt: new Date(Date.now() - 5 * 60 * 60 * 1000).toISOString(),
    additions: 7,
    deletions: 3,
    author: 'quill',
    bodySnippet: 'Retries the fetch once the index lock clears instead of dropping the repository from the queue.',
  },
  {
    ...PREVIEW_PR_BASE,
    number: 40,
    title: 'chore(deps): bump golang.org/x/sync from 0.18.0 to 0.19.0',
    reviewDecision: 'REVIEW_REQUIRED',
    checkStatus: 'pending',
    headBranch: 'dependabot/go_modules/golang.org/x/sync-0.19.0',
    isDraft: false,
    createdAt: new Date(Date.now() - 40 * 60 * 1000).toISOString(),
    additions: 2,
    deletions: 2,
    author: 'dependabot[bot]',
    bodySnippet: 'Bumps golang.org/x/sync from 0.18.0 to 0.19.0.',
  },
];

const noop = () => {};
const neverSelected = () => false;

/**
 * Live preview of the Pull Requests list: sample pull requests drawn by the
 * same row components the destination uses, in the chosen layout, with the
 * chosen display fields and description snippets. Inert, so the sample rows
 * cannot be selected or followed.
 */
function PRLayoutPreview({ layout, fields, expanded }: Readonly<{ layout: PRLayout; fields: PRDisplayFields; expanded: boolean }>) {
  return (
    <figure {...SEARCH_SKIP} className="m-0 space-y-1.5">
      <figcaption className="text-[10px] uppercase tracking-wider text-[var(--arc-text-tertiary)]">Preview</figcaption>
      <Surface
        as="div"
        inert
        data-testid="pr-layout-preview"
        data-layout={layout}
        className="rounded-lg overflow-hidden p-0 bg-[var(--arc-bg-deep)]/40 border-[var(--arc-border)]/50"
      >
        <PRGroup
          repoName={PREVIEW_REPO}
          prs={PREVIEW_PRS}
          layout={layout}
          displayFields={fields}
          expandedView={expanded}
          isSelected={neverSelected}
          onToggle={noop}
        />
      </Surface>
    </figure>
  );
}
