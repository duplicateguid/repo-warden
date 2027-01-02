import { useCallback } from 'react';
import { Terminal, Clock, Monitor, AlertTriangle, HardDrive, Globe, SquarePen } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import { Label } from '@loom/ui/label';
import type { AgentCli, AppConfig, CopilotModels } from '../../api/client';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { formatClusterPollInterval, formatRefreshInterval, DEFAULT_COPILOT_MODEL, DEFAULT_CLAUDE_MODEL } from './settingsValues';
import { SettingsPanel } from './SettingsSections';
import { AgentCliFields, CopilotModelField } from './AgentCliFields';
import { WeightBudgetField } from './WeightBudgetField';
import type { SaveConfig, Setter } from './useSettingsConfig';

const AUTO_PRUNE_LABEL = 'Remove stale worktrees automatically';
const DAILY_SCAN_LABEL = 'Daily security scan';
const ASSISTED_REBASE_LABEL = 'Assisted rebase';
const JOBS_LABEL = 'Background jobs';
const TEXT_INPUT_CLASS = 'w-full px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-cyan)] focus:ring-1 focus:ring-[var(--arc-accent-cyan)]/30 transition-colors text-sm';

/** A setting that is on or off, saved as soon as it is flipped. */
function SwitchRow({ label, checked, onCheckedChange, children }: Readonly<{
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  /** What the setting does, shown below the label. */
  children: React.ReactNode;
}>) {
  return (
    <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between gap-4`}>
      <div>
        <Label className="text-sm text-[var(--arc-text-primary)]">{label}</Label>
        <p className="text-xs text-[var(--arc-text-muted)]">{children}</p>
      </div>
      <Switch aria-label={label} checked={checked} onCheckedChange={onCheckedChange} />
    </Surface>
  );
}

/** The General tab. Its drafts live in the parent, which loads and debounces them. */
export function GeneralSettings({
  config,
  saveConfig,
  clustersEnabled,
  terminalEmulator,
  setTerminalEmulator,
  editor,
  setEditor,
  agentCli,
  copilotModel,
  setCopilotModel,
  copilotModels,
  refreshInterval,
  setRefreshInterval,
  clusterPollInterval,
  setClusterPollInterval,
  sessionSizeMB,
  setSessionSizeMB,
  serverPort,
  setServerPort,
}: Readonly<{
  config: AppConfig | null;
  saveConfig: SaveConfig;
  clustersEnabled: boolean;
  terminalEmulator: string;
  setTerminalEmulator: Setter<string>;
  editor: string;
  setEditor: Setter<string>;
  agentCli: AgentCli;
  copilotModel: string;
  setCopilotModel: React.Dispatch<React.SetStateAction<string>>;
  copilotModels: CopilotModels | null;
  refreshInterval: number;
  setRefreshInterval: Setter<number>;
  clusterPollInterval: number;
  setClusterPollInterval: Setter<number>;
  sessionSizeMB: number;
  setSessionSizeMB: Setter<number>;
  serverPort: number;
  setServerPort: Setter<number>;
}>) {
  // The Claude model is read straight from the saved config:
  // it is a select that persists on change, so there is no draft state.
  const claudeModel = config?.claude?.model || DEFAULT_CLAUDE_MODEL;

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

  return (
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
          className={TEXT_INPUT_CLASS}
        />
        <p className="text-xs text-[var(--arc-text-muted)]">The terminal emulator used when opening a repository</p>
      </Surface>

      {/* The command behind "Open in editor" */}
      <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
        <label htmlFor="settings-editor" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <SquarePen className="w-4 h-4 text-[var(--arc-accent-cyan)]" />
          Editor
        </label>
        <input
          id="settings-editor"
          type="text"
          value={editor}
          onChange={(e) => setEditor(e.target.value)}
          placeholder="e.g. code, zed, nvim"
          className={TEXT_INPUT_CLASS}
        />
        <p className="text-xs text-[var(--arc-text-muted)]">
          The command used by Open in editor. Leave empty to use <code>$VISUAL</code>, then <code>$EDITOR</code>; under
          the background service these are the values saved by <code>arc daemon install</code>.
        </p>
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

      {/* Agent resolution of rebase conflicts, run by the CLI above; off by default */}
      <SwitchRow
        label={ASSISTED_REBASE_LABEL}
        checked={config?.assisted_rebase === true}
        onCheckedChange={(checked) => { void saveConfig({ assisted_rebase: checked }); }}
      >
        When a sync stops on a rebase conflict, run the AI CLI above in that repository, on your working
        tree, to resolve the conflicts and continue the rebase. Arcanum checks the result, then
        force-pushes the branch (with lease), or else rolls the rebase back.
      </SwitchRow>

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
      <SwitchRow
        label={AUTO_PRUNE_LABEL}
        checked={config?.worktree_auto_prune === true}
        onCheckedChange={(checked) => { void saveConfig({ worktree_auto_prune: checked }); }}
      >
        After each auto-refresh and <code>arc sync</code>, remove landed and orphaned worktrees.
        A removed worktree takes its git-ignored files (build output, a local <code>.env</code>) with it.
      </SwitchRow>

      {/* Background security scan; on by default, and the server always sends it */}
      <SwitchRow
        label={DAILY_SCAN_LABEL}
        checked={config?.daily_scan !== false}
        onCheckedChange={(checked) => { void saveConfig({ daily_scan: checked }); }}
      >
        Scan each repository for vulnerabilities in the background when it has no security scan from
        the last 24 hours.
      </SwitchRow>

      {/* Without pueue this changes nothing; on unless it was turned off */}
      <SwitchRow
        label={JOBS_LABEL}
        checked={config?.jobs?.enabled !== false}
        onCheckedChange={(checked) => { void saveConfig({ jobs: { enabled: checked } }); }}
      >
        With pueue installed, run commands, cantrips, CVE fixes and agent sessions apart from the page
        and the server, so that they go on when either is closed or restarted. Turned off, new ones
        do not, and those that already run go on.
      </SwitchRow>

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

      <WeightBudgetField
        saved={config?.instructions?.weight_budget_tokens}
        saveConfig={saveConfig}
      />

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
  );
}
