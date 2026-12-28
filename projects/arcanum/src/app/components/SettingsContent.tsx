import { useState, useRef, useCallback } from 'react';
import { Plus, X, FolderOpen, Terminal, Clock, Monitor, Sparkles, AlertTriangle, Zap, Star, Hexagon, Wind, Orbit, Gem, HardDrive, Globe, SwatchBook, LoaderCircle, Type, PanelLeft, Tag } from 'lucide-react';
import { Tabs } from '@loom/ui/tabs';
import { ShellRail } from '../shell/skinnedNav';
import { Switch } from '@loom/ui/switch';
import { Input } from '@loom/ui/input';
import { Label } from '@loom/ui/label';
import { api, type AppConfig, type PRDisplayFields, type PRLayout } from '../api/client';
import { defaultPRDisplayFields } from './PRBadge';
import { AppearancePreview } from './AppearancePreview';
import { BLOCK_PANEL_CLASS, TILE_PANEL_CLASS } from './settingsPanelClasses';
import { normalizeQuery, searchGroup, searchable, useSettingsSearch } from './settingsSearch';
import { OpenSurfaces, Surface } from '../skins/primitives/Surface';
import { toast } from 'sonner';
import type { AnimationLayers } from './BackgroundAnimation';
import { useSkin } from '../skins/useSkin';
import { NotificationSettings } from './notifications/NotificationSettings';
import { type SettingsConfigSnapshot, pluralize, formatClusterPollInterval, formatRefreshInterval, DEFAULT_COPILOT_MODEL, DEFAULT_CLAUDE_MODEL, getAgentCli } from './settings/settingsValues';
import { useDebounce, useLoadSettings, useDebouncedConfigSaves, useCopilotModels } from './settings/useSettingsConfig';
import { SearchingContext, SettingsPanel, CollapsibleSection, getSettingsSections } from './settings/SettingsSections';
import { AgentCliFields, CopilotModelField } from './settings/AgentCliFields';
import { UpdatesSettings } from './settings/UpdatesSettings';
import { FontSettings } from './settings/FontSettings';
import { BackgroundGlyphsControl, LayerToggle } from './settings/AnimationControls';
import { LayoutSettings } from './settings/LayoutSettings';
import { SegmentedControl } from './settings/SegmentedControl';
import { SKIN_LABEL, RepoCardSettings } from './settings/RepoCardSettings';
import { ThemePicker } from './settings/ThemePicker';
import { PRFieldToggle } from './settings/PRFieldToggle';
import { PR_LAYOUT_OPTIONS, PRLayoutPreview } from './settings/PRLayoutPreview';

export { type SettingsConfigSnapshot, pluralize, formatClusterPollInterval, formatRefreshInterval, DEFAULT_COPILOT_MODEL, DEFAULT_AGENT_CLI, DEFAULT_CLAUDE_MODEL, AGENT_CLI_OPTIONS, CLAUDE_MODEL_OPTIONS, getAgentCli, buildClaudeModelOptions, buildCopilotModelOptions, isCopilotModelStale, getCopilotSourceNotice, type DerivedSettingsState, deriveSettingsState } from './settings/settingsValues';
export { PREVIEW_PRS } from './settings/PRLayoutPreview';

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

const DISPLAY_FIELDS_TITLE = 'Display Fields';
const PANE_BEHAVIOUR_TITLE = 'Pane Behaviour';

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
