import { useState, useEffect } from 'react';
import { api, type AppConfig, type CopilotModels, type PRDisplayFields, type PRLayout } from '../../api/client';
import { toast } from 'sonner';
import { type SettingsConfigSnapshot, deriveSettingsState } from './settingsValues';
import { errorMessage } from '../../lib/errorMessage';

export function useDebounce<T>(value: T, delay: number): T {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return debounced;
}

export type Setter<T> = (value: T) => void;
export type SaveConfig = (partial: Partial<AppConfig>, options?: { showToast?: boolean }) => Promise<AppConfig | null>;

type SettingsLoadActions = {
  initialLoadRef: React.RefObject<boolean>;
  prevConfigRef: React.RefObject<SettingsConfigSnapshot | null>;
  setLoading: Setter<boolean>;
  setConfig: Setter<AppConfig | null>;
  setTerminalEmulator: Setter<string>;
  setEditor: Setter<string>;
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
  actions.setEditor(settings.editor);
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

export function useLoadSettings(actions: SettingsLoadActions): void {
  useEffect(() => {
    actions.initialLoadRef.current = true;
    actions.setLoading(true);
    api.getConfig()
      .then((cfg) => {
        applyLoadedSettings(cfg, actions);
        setTimeout(() => { actions.initialLoadRef.current = false; }, 100);
      })
      .catch((err) => {
        toast.error(`Failed to load settings: ${errorMessage(err)}`);
      })
      .finally(() => actions.setLoading(false));
  }, []);
}

type DebouncedSaveInputs = {
  initialLoadRef: React.RefObject<boolean>;
  prevConfigRef: React.RefObject<SettingsConfigSnapshot | null>;
  debouncedTerminal: string;
  debouncedEditor: string;
  debouncedPort: number;
  saveConfig: SaveConfig;
};

export function useDebouncedConfigSaves(inputs: DebouncedSaveInputs): void {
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
    if (inputs.debouncedEditor !== prevConfigRef.current.editor) {
      prevConfigRef.current.editor = inputs.debouncedEditor;
      void saveConfig({ editor: inputs.debouncedEditor });
    }
  }, [initialLoadRef, inputs.debouncedEditor, prevConfigRef, saveConfig]);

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
export function useCopilotModels(enabled: boolean): CopilotModels | null {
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
