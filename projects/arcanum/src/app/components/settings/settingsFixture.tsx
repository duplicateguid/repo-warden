import { vi } from 'vitest';
import { render, screen, waitFor, within } from '@testing-library/react';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { apiMock, autoReloadMock, notificationMock } from './settingsMocks';
import { ThemeProvider } from '../../context/ThemeContext';
import { AppearanceProvider } from '../../context/AppearanceContext';
import { SettingsContent } from '../SettingsContent';
import { defaultNotificationPreferences } from '../../lib/notification-types';
import type { AnimationLayers } from '../BackgroundAnimation';
import type { SkinId } from '../../skins/registry';

/*
 * Renders Settings with its API mocked. Importing this module installs the
 * mocks, so a test imports it before anything that loads the API client.
 */

vi.mock('../../api/client', async () => ({
  api: (await import('./settingsMocks')).apiMock,
}));

vi.mock('../../api/notifications', async () => (await import('./settingsMocks')).notificationMock);

vi.mock('../../context/NotificationContext', async () => {
  const { notificationMock } = await import('./settingsMocks');
  return {
    useNotificationContext: () => ({
      updatePreferences: notificationMock.syncPreferences,
    }),
  };
});

vi.mock('../../hooks/useAutoReloadOnUpdate', async () => (await import('./settingsMocks')).autoReloadMock);

// jsdom in this project doesn't expose localStorage by default; ThemeProvider
// reads it for the persisted theme, so provide a minimal in-memory stub.
if (typeof globalThis.localStorage === 'undefined') {
  const store = new Map<string, string>();
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
      setItem: (k: string, v: string) => store.set(k, String(v)),
      removeItem: (k: string) => store.delete(k),
      clear: () => store.clear(),
    },
  });
}

export const baseConfig = {
  repos: [],
  scan_roots: [],
  pinned_repos: [],
  server_port: 8420,
  refresh_interval: 30,
  max_session_size_mb: 2,
  terminal_emulator: '',
  editor: '',
  pr_display: { review_decision: true, ci_status: true, diff_stats: true, age: true, target_branch: true, draft: true },
  pr_layout: 'current' as const,
  cluster_poll_interval: 300,
  daily_scan: true,
  assisted_rebase: false,
  // Most Settings tests exercise the Copilot model field, which only renders
  // while Copilot is the selected agent CLI.
  agent_cli: 'copilot' as 'claude' | 'copilot',
  claude: { model: 'default' },
  copilot: { model: 'claude-opus-5' },
  theme: 'tokyo-night',
};

export const copilotModelsResponse = {
  models: [
    { id: 'auto', name: 'Auto' },
    { id: 'claude-sonnet-5', name: 'Claude Sonnet 5' },
    { id: 'claude-opus-5', name: 'Claude Opus 5' },
  ],
  configured: 'claude-opus-5',
  resolved: 'claude-opus-5',
  corrected: false,
  source: 'cli',
};

export const allLayers: AnimationLayers = {
  glyphs: true,
  connections: true,
  dustMotes: true,
  pluginGlyphs: true,
  orbs: true,
  constellationFlare: true,
  glyphIgnition: true,
  chainLightning: true,
  phaseShift: true,
  soulSplit: true,
};

export const linuxCapabilities = {
  os: 'linux',
  service_management: true,
  in_app_update: true,
  bare_url: true,
  zellij_reaper: true,
};

export const darwinCapabilities = {
  os: 'darwin',
  service_management: false,
  in_app_update: false,
  bare_url: false,
  zellij_reaper: false,
};

export function setupMocks(config: typeof baseConfig = baseConfig) {
  vi.clearAllMocks();
  localStorage.clear();
  apiMock.getConfig.mockResolvedValue(config);
  apiMock.updateConfig.mockImplementation((patch: Record<string, unknown>) =>
    Promise.resolve({ ...config, ...patch }),
  );
  apiMock.getCopilotModels.mockResolvedValue(copilotModelsResponse);
  apiMock.forceUpdate.mockResolvedValue({ status: 'noop', version: '0.0.0' });
  apiMock.getVersion.mockResolvedValue({ version: '0.0.0', capabilities: linuxCapabilities });
  apiMock.scan.mockResolvedValue({ found: 0, added: 0 });
  notificationMock.getNotificationPreferences.mockResolvedValue(defaultNotificationPreferences());
  notificationMock.updateNotificationPreferences.mockImplementation((prefs) => Promise.resolve(prefs));
  autoReloadMock.isAutoReloadEnabled.mockReturnValue(true);
}

/**
 * The Copilot model field renders once the config says Copilot is the agent
 * CLI, as a free-text input until the model list arrives; wait for the select.
 */
export async function findCopilotModelSelect(): Promise<HTMLElement> {
  await waitFor(() => expect(screen.getByLabelText('Copilot Model').tagName).toBe('SELECT'));
  return screen.getByLabelText('Copilot Model');
}

export function renderSettings(props?: {
  animationEnabled?: boolean;
  animationLayers?: AnimationLayers;
  onAnimationToggle?: (enabled: boolean) => void;
  onLayersChange?: (layers: AnimationLayers) => void;
  onConfigChanged?: () => void;
  clustersEnabled?: boolean;
  searchQuery?: string;
}) {
  const tree = (searchQuery?: string) => (
    <DndProvider backend={HTML5Backend}>
      <ThemeProvider>
        <AppearanceProvider>
          <SettingsContent
            animationEnabled={props?.animationEnabled ?? true}
            onAnimationToggle={props?.onAnimationToggle ?? vi.fn()}
            animationLayers={props?.animationLayers ?? allLayers}
            onLayersChange={props?.onLayersChange ?? vi.fn()}
            onConfigChanged={props?.onConfigChanged ?? vi.fn()}
            clustersEnabled={props?.clustersEnabled}
            searchQuery={searchQuery}
          />
        </AppearanceProvider>
      </ThemeProvider>
    </DndProvider>
  );
  const view = render(tree(props?.searchQuery));
  return { ...view, search: (query: string) => view.rerender(tree(query)) };
}

export function switchNearText(label: string, occurrence = 0): HTMLElement {
  const text = screen.getAllByText(label)[occurrence];
  let container = text.parentElement;
  while (container) {
    const switches = within(container).queryAllByRole('switch');
    if (switches.length === 1) return switches[0];
    container = container.parentElement;
  }
  throw new Error(`No switch container for ${label}`);
}

export function openAppearanceSections() {
  for (const key of [
    'arcanum-appearance-section-theme',
    'arcanum-appearance-section-fonts',
    'arcanum-appearance-section-layout',
    'arcanum-appearance-section-repo-cards',
    'arcanum-appearance-section-animation',
  ]) {
    localStorage.setItem(key, 'true');
  }
}

/** A skin that draws Ledger's pull request list, so `pr_layout` applies. */
export function chooseSkin(skin: SkinId) {
  localStorage.setItem('arcanum-appearance', JSON.stringify({ skin }));
}
