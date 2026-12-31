import { useState, useRef, useCallback } from 'react';
import { Tabs } from '@loom/ui/tabs';
import { ShellRail } from '../shell/skinnedNav';
import { api, type AppConfig, type PRDisplayFields, type PRLayout } from '../api/client';
import { defaultPRDisplayFields } from './PRBadge';
import { normalizeQuery, useSettingsSearch } from './settingsSearch';
import { OpenSurfaces } from '../skins/primitives/Surface';
import { toast } from 'sonner';
import type { AnimationLayers } from './BackgroundAnimation';
import { NotificationSettings } from './notifications/NotificationSettings';
import { type SettingsConfigSnapshot, DEFAULT_COPILOT_MODEL, changesRepoList, getAgentCli } from './settings/settingsValues';
import { useDebounce, useLoadSettings, useDebouncedConfigSaves, useCopilotModels } from './settings/useSettingsConfig';
import { SearchingContext, SettingsPanel, getSettingsSections } from './settings/SettingsSections';
import { UpdatesSettings } from './settings/UpdatesSettings';
import { GeneralSettings } from './settings/GeneralSettings';
import { RepositoriesSettings } from './settings/RepositoriesSettings';
import { AppearanceSettings } from './settings/AppearanceSettings';
import { PullRequestSettings } from './settings/PullRequestSettings';
import { errorMessage } from '../lib/errorMessage';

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

function renderSettingsBody(loading: boolean, content: React.ReactNode): React.ReactNode {
  if (!loading) return content;
  return (
    <div className="flex items-center justify-center py-16">
      <div className="w-6 h-6 border-2 border-[var(--arc-accent-cyan)] border-t-transparent rounded-full animate-spin" />
    </div>
  );
}

export function SettingsContent({ animationEnabled, onAnimationToggle, animationLayers, onLayersChange, onConfigChanged, clustersEnabled = false, searchQuery = '' }: SettingsContentProps) {
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [loading, setLoading] = useState(false);

  // General tab state
  const [terminalEmulator, setTerminalEmulator] = useState('');
  const [editor, setEditor] = useState('');
  const [refreshInterval, setRefreshInterval] = useState(30);
  const [clusterPollInterval, setClusterPollInterval] = useState(300);
  const [serverPort, setServerPort] = useState(8420);
  const [sessionSizeMB, setSessionSizeMB] = useState(2);
  const [copilotModel, setCopilotModel] = useState(DEFAULT_COPILOT_MODEL);
  const agentCli = getAgentCli(config);
  const copilotModels = useCopilotModels(agentCli === 'copilot');

  // Pull Requests tab state
  const [prDisplay, setPrDisplay] = useState<PRDisplayFields>(defaultPRDisplayFields);
  const [prLayout, setPrLayout] = useState<PRLayout>('current');

  // Pull Requests pane state
  const [prCacheTTL, setPrCacheTTL] = useState(120);
  const [prExpanded, setPrExpanded] = useState(false);

  // Track initial values to avoid saving on load
  const initialLoadRef = useRef(true);
  const prevConfigRef = useRef<SettingsConfigSnapshot | null>(null);

  useLoadSettings({
    initialLoadRef,
    prevConfigRef,
    setLoading,
    setConfig,
    setTerminalEmulator,
    setEditor,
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
      // A refetch reads git status in every repository.
      if (changesRepoList(partial)) {
        onConfigChanged?.();
      }
      return updated;
    } catch (err) {
      toast.error(`Failed to save: ${errorMessage(err)}`);
      return null;
    }
  }, [onConfigChanged]);

  // Debounced saves for text inputs
  const debouncedTerminal = useDebounce(terminalEmulator, 800);
  const debouncedEditor = useDebounce(editor, 800);
  const debouncedPort = useDebounce(serverPort, 800);

  useDebouncedConfigSaves({
    initialLoadRef,
    prevConfigRef,
    debouncedTerminal,
    debouncedEditor,
    debouncedPort,
    saveConfig,
  });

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

            <GeneralSettings
              config={config}
              saveConfig={saveConfig}
              clustersEnabled={clustersEnabled}
              terminalEmulator={terminalEmulator}
              setTerminalEmulator={setTerminalEmulator}
              editor={editor}
              setEditor={setEditor}
              agentCli={agentCli}
              copilotModel={copilotModel}
              setCopilotModel={setCopilotModel}
              copilotModels={copilotModels}
              refreshInterval={refreshInterval}
              setRefreshInterval={setRefreshInterval}
              clusterPollInterval={clusterPollInterval}
              setClusterPollInterval={setClusterPollInterval}
              sessionSizeMB={sessionSizeMB}
              setSessionSizeMB={setSessionSizeMB}
              serverPort={serverPort}
              setServerPort={setServerPort}
            />
            <RepositoriesSettings
              config={config}
              setConfig={setConfig}
              saveConfig={saveConfig}
              onConfigChanged={onConfigChanged}
            />
            <AppearanceSettings
              searching={searching}
              animationEnabled={animationEnabled}
              onAnimationToggle={onAnimationToggle}
              animationLayers={animationLayers}
              onLayersChange={onLayersChange}
            />
            <PullRequestSettings
              saveConfig={saveConfig}
              prDisplay={prDisplay}
              setPrDisplay={setPrDisplay}
              prLayout={prLayout}
              setPrLayout={setPrLayout}
              prCacheTTL={prCacheTTL}
              setPrCacheTTL={setPrCacheTTL}
              prExpanded={prExpanded}
              setPrExpanded={setPrExpanded}
            />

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
