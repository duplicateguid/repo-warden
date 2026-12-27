import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { ThemeProvider } from '../context/ThemeContext';
import { AppearanceProvider } from '../context/AppearanceContext';
import { SettingsContent, PREVIEW_PRS, pluralize, buildCopilotModelOptions, buildClaudeModelOptions, getAgentCli, isCopilotModelStale, getCopilotSourceNotice } from './SettingsContent';
import { defaultNotificationPreferences } from '../lib/notification-types';
import type { AnimationLayers } from './BackgroundAnimation';
import { HIDDEN_ATTR } from './settingsSearch';
import { SKINS, type SkinId } from '../skins/registry';

const apiMock = vi.hoisted(() => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  getCopilotModels: vi.fn(),
  forceUpdate: vi.fn(),
  getVersion: vi.fn(),
  scan: vi.fn(),
}));

const notificationMock = vi.hoisted(() => ({
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
  getNotificationMetadata: vi.fn(),
  syncPreferences: vi.fn(),
}));

const autoReloadMock = vi.hoisted(() => ({
  isAutoReloadEnabled: vi.fn(() => true),
  setAutoReloadEnabled: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('../api/notifications', () => ({
  getNotificationPreferences: notificationMock.getNotificationPreferences,
  updateNotificationPreferences: notificationMock.updateNotificationPreferences,
  getNotificationMetadata: notificationMock.getNotificationMetadata,
}));

vi.mock('../context/NotificationContext', () => ({
  useNotificationContext: () => ({
    updatePreferences: notificationMock.syncPreferences,
  }),
}));

vi.mock('../hooks/useAutoReloadOnUpdate', () => ({
  isAutoReloadEnabled: autoReloadMock.isAutoReloadEnabled,
  setAutoReloadEnabled: autoReloadMock.setAutoReloadEnabled,
}));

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

const baseConfig = {
  repos: [],
  scan_roots: [],
  pinned_repos: [],
  server_port: 8420,
  refresh_interval: 30,
  max_session_size_mb: 2,
  terminal_emulator: '',
  pr_display: { review_decision: true, ci_status: true, diff_stats: true, age: true, target_branch: true, draft: true },
  pr_layout: 'current' as const,
  cluster_poll_interval: 300,
  // Most of this file exercises the Copilot model field, which only renders
  // while Copilot is the selected agent CLI.
  agent_cli: 'copilot' as 'claude' | 'copilot',
  claude: { model: 'default' },
  copilot: { model: 'claude-opus-5' },
  theme: 'tokyo-night',
};

const copilotModelsResponse = {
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

const allLayers: AnimationLayers = {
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

function setupMocks(config: typeof baseConfig = baseConfig) {
  vi.clearAllMocks();
  localStorage.clear();
  apiMock.getConfig.mockResolvedValue(config);
  apiMock.updateConfig.mockImplementation((patch: Record<string, unknown>) =>
    Promise.resolve({ ...config, ...patch }),
  );
  apiMock.getCopilotModels.mockResolvedValue(copilotModelsResponse);
  apiMock.forceUpdate.mockResolvedValue({ status: 'noop', version: '0.0.0' });
  apiMock.getVersion.mockResolvedValue({ version: '0.0.0' });
  apiMock.scan.mockResolvedValue({ found: 0, added: 0 });
  notificationMock.getNotificationPreferences.mockResolvedValue(defaultNotificationPreferences());
  notificationMock.updateNotificationPreferences.mockImplementation((prefs) => Promise.resolve(prefs));
  notificationMock.getNotificationMetadata.mockResolvedValue({
    categories: ['refresh', 'security', 'command', 'system'],
    digestWindows: ['30s', '2m', '5m', '15m'],
    severities: ['info', 'success', 'warning', 'error'],
  });
  autoReloadMock.isAutoReloadEnabled.mockReturnValue(true);
}

/**
 * The Copilot model field renders once the config says Copilot is the agent
 * CLI, as a free-text input until the model list arrives; wait for the select.
 */
async function findCopilotModelSelect(): Promise<HTMLElement> {
  await waitFor(() => expect(screen.getByLabelText('Copilot Model').tagName).toBe('SELECT'));
  return screen.getByLabelText('Copilot Model');
}

function renderSettings(props?: {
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

function switchNearText(label: string, occurrence = 0): HTMLElement {
  const text = screen.getAllByText(label)[occurrence];
  let container = text.parentElement;
  while (container) {
    const switches = within(container).queryAllByRole('switch');
    if (switches.length === 1) return switches[0];
    container = container.parentElement;
  }
  throw new Error(`No switch container for ${label}`);
}

function openAppearanceSections() {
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
function chooseSkin(skin: SkinId) {
  localStorage.setItem('arcanum-appearance', JSON.stringify({ skin }));
}

describe('SettingsContent — PR list layout selector', () => {
  beforeEach(() => {
    setupMocks();
    chooseSkin('ledger');
  });

  it('persists the chosen layout via updateConfig', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    await user.click(await screen.findByRole('button', { name: 'Cards' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ pr_layout: 'b' });
    }, { timeout: 10000 });
  });

  it('renders all four layout options', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    expect(await screen.findByRole('button', { name: 'Current' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Refined List' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cards' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Status Grid' })).toBeInTheDocument();
  });

  it('redraws the preview in the chosen layout', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    const preview = await screen.findByTestId('pr-layout-preview');
    expect(preview).toHaveAttribute('data-layout', 'current');
    expect(preview).toHaveAttribute('inert');
    expect(within(preview).queryByText('Diff · Age')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Status Grid' }));

    expect(preview).toHaveAttribute('data-layout', 'c');
    expect(within(preview).getByText('Diff · Age')).toBeInTheDocument();
  });

  it('shows description snippets in the preview only when Expanded view is on', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    const preview = await screen.findByTestId('pr-layout-preview');
    const snippet = PREVIEW_PRS[0].bodySnippet;
    expect(within(preview).queryByText(snippet)).not.toBeInTheDocument();

    await user.click(switchNearText('Expanded view'));

    expect(within(preview).getByText(snippet)).toBeInTheDocument();
  });

  it('no longer offers the auto-open toggle, which nothing reads', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    await screen.findByTestId('pr-layout-preview');
    expect(screen.queryByText('Auto-open on repo click')).not.toBeInTheDocument();
  });
});

describe('SettingsContent — tracked repositories list', () => {
  beforeEach(() => {
    setupMocks({ ...baseConfig, repos: [{ path: '/home/dev/projects/arcanum' }] as never[] });
  });

  it('fills the height of the tab instead of scrolling inside a fixed box', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Repositories'));
    const list = (await screen.findAllByTitle('Remove repository'))[0].closest('.overflow-y-auto');

    expect(list).toHaveClass('flex-1', 'min-h-0');
    expect(list?.className).not.toMatch(/max-h-/);
  });
});

describe('pluralize', () => {
  it('returns the singular form for exactly one', () => {
    expect(pluralize(1, 'repo')).toBe('repo');
  });

  it('returns the default plural form for zero and many', () => {
    expect(pluralize(0, 'repo')).toBe('repos');
    expect(pluralize(2, 'repo')).toBe('repos');
  });

  it('uses an explicit irregular plural when provided', () => {
    expect(pluralize(3, 'entry', 'entries')).toBe('entries');
    expect(pluralize(1, 'entry', 'entries')).toBe('entry');
  });
});

describe('SettingsContent — scan root concurrency guard', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('does not start a second scan when Enter is pressed while one is in progress', async () => {
    const user = userEvent.setup();
    let resolveScan: (value: { found: number; added: number }) => void = () => {};
    apiMock.scan.mockImplementation(
      () =>
        new Promise<{ found: number; added: number }>((resolve) => {
          resolveScan = resolve;
        }),
    );

    renderSettings();

    await user.click(await screen.findByRole('tab', { name: 'Repositories' }));

    const input = await screen.findByLabelText('Scan Roots');
    await user.type(input, '/home/user/projects');

    // First Enter kicks off the scan and clears the input. Re-typing and pressing
    // Enter again while the scan is still in progress must be ignored because the
    // handler now short-circuits on scanningRoot (matching the disabled button).
    await user.type(input, '{Enter}');
    await user.type(input, '/home/user/projects');
    await user.type(input, '{Enter}');

    expect(apiMock.scan).toHaveBeenCalledTimes(1);

    resolveScan({ found: 0, added: 0 });
    await waitFor(() => {
      expect(apiMock.getConfig).toHaveBeenCalled();
    });
  }, 15000);
});

describe('SettingsContent — a skin with its own pull request list', () => {
  beforeEach(() => {
    setupMocks();
  });

  it.each([
    { skin: 'ledger', shown: true },
    { skin: 'tarot', shown: false },
  ] as const)('offers the list layout and its preview under $skin: $shown', async ({ skin, shown }) => {
    const user = userEvent.setup();
    chooseSkin(skin);
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    expect(await screen.findByText('Display Fields')).toBeInTheDocument();
    expect(screen.queryByText('List Layout') !== null).toBe(shown);
    expect(screen.queryByTestId('pr-layout-preview') !== null).toBe(shown);
    expect(screen.queryByText(/the preview above updates/) !== null).toBe(shown);
    expect(screen.queryByText('Expanded view') !== null).toBe(shown);
    expect(screen.queryByText(/how much of each PR/) !== null).toBe(shown);
  });
});

describe('SettingsContent — Appearance style panel', () => {
  beforeEach(() => {
    setupMocks();
    openAppearanceSections();
  });

  it('names the Style section once', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));

    expect(await screen.findAllByText('Style')).toHaveLength(1);
  });

  it('keeps the skin when the fonts are reset', async () => {
    const user = userEvent.setup();
    chooseSkin('ledger');
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(screen.getByLabelText('Increase Interface size'));
    await user.click(screen.getByRole('button', { name: /Reset/ }));

    expect(screen.getByRole('button', { name: SKINS.ledger.label })).toHaveAttribute('aria-pressed', 'true');
    expect(JSON.parse(localStorage.getItem('arcanum-appearance') ?? '{}').skin).toBe('ledger');
  });
});

describe('SettingsContent — Appearance repo-card version toggle', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('keeps the Style section collapsed by default', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));

    // Trigger is present, but its content (the toggle) is hidden until expanded.
    expect(await screen.findByRole('button', { name: 'Style' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Show repo version on cards')).not.toBeInTheDocument();
  });

  it('persists the skin via updateConfig when expanded', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));
    await user.click(await screen.findByRole('button', { name: 'Ledger' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ skin: 'ledger' }) }),
      );
    });
  });

  it('offers a Card title font beside the other font groups', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: /Fonts/ }));

    expect(await screen.findByText('Card title')).toBeInTheDocument();
  });

  it.each([
    { skin: 'tarot', shown: true },
    { skin: 'ledger', shown: false },
  ])('shows the card font and card labels under $skin: $shown', async ({ skin, shown }) => {
    const user = userEvent.setup();
    openAppearanceSections();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: SKINS[skin as SkinId].label }));

    expect(screen.queryByText('Card title') !== null).toBe(shown);
    expect(screen.queryByText('Card labels') !== null).toBe(shown);
  });

  it('draws the settings blocks open on a paper skin, without a frame each', async () => {
    renderSettings();

    const block = (await screen.findByLabelText('Server Port')).closest('.arc-block');

    expect(block).not.toBeNull();
    expect(screen.queryByTestId('surface-frame')).not.toBeInTheDocument();
  });

  it('persists the background glyph set', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: /Background Animation/ }));
    await user.click(await screen.findByRole('button', { name: 'Arcane' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ background_glyphs: 'arcane' }) }),
      );
    });
  });

  it('persists the version toggle via updateConfig when expanded', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));

    const toggle = await screen.findByLabelText('Show repo version on cards');
    await user.click(toggle);

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ show_version: false }) }),
      );
    });
  });

  describe('SettingsContent — extended settings coverage', () => {
    beforeEach(() => {
      setupMocks();
    });

    it('renders expanded appearance settings and persists theme, fonts, layout, cards, and layers', async () => {
      const user = userEvent.setup();
      const onAnimationToggle = vi.fn();
      const onLayersChange = vi.fn();
      openAppearanceSections();

      renderSettings({ onAnimationToggle, onLayersChange });
      await user.click(await screen.findByText('Appearance'));

      await user.click(await screen.findByRole('button', { name: /Synthwave/ }));
      await user.click(screen.getByLabelText('Increase Interface size'));
      await user.click(screen.getByLabelText('Decrease Code & Output size'));
      await user.click(screen.getByRole('button', { name: /Reset/ }));
      await user.click(screen.getByRole('button', { name: 'Medium' }));
      await user.click(screen.getByRole('button', { name: 'Extra Wide' }));
      await user.click(screen.getByLabelText('Compact density'));
      await user.click(screen.getByLabelText('Show repo version on cards'));
      await user.click(switchNearText('Background Animation', 1));
      await user.click(switchNearText('Glyphs'));
      await user.click(switchNearText('Constellation Flare'));

      expect(screen.getByText('The quick brown fox jumps over the lazy dog')).toBeInTheDocument();
      expect(screen.getByText("$ git status --short | grep '^??'")).toBeInTheDocument();
      expect(onAnimationToggle).toHaveBeenCalledWith(false);
      expect(onLayersChange).toHaveBeenCalledWith(expect.objectContaining({ glyphs: false }));
      expect(onLayersChange).toHaveBeenCalledWith(expect.objectContaining({ constellationFlare: false }));
      await waitFor(() => {
        expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ theme: 'synthwave' }));
        expect(apiMock.updateConfig).toHaveBeenCalledWith(
          expect.objectContaining({ appearance: expect.objectContaining({ sidebar_icon_size: 'medium' }) }),
        );
      });
    }, 15000);

    it('updates pull request display fields, preview badge, cache, and pane toggles', async () => {
      const user = userEvent.setup();
      chooseSkin('ledger');
      renderSettings();

      await user.click(await screen.findByText('Pull Requests'));
      expect(await screen.findByText('✓ Approved')).toBeInTheDocument();
      expect(screen.getByText('+42')).toBeInTheDocument();
      expect(screen.getAllByText('→ main')).toHaveLength(PREVIEW_PRS.length);

      await user.click(switchNearText('Review Decision'));
      await waitFor(() => {
        expect(apiMock.updateConfig).toHaveBeenCalledWith(
          expect.objectContaining({ pr_display: expect.objectContaining({ review_decision: false }) }),
        );
      });
      expect(screen.queryByText('✓ Approved')).not.toBeInTheDocument();

      const ttlInput = screen.getByDisplayValue('120');
      await user.click(ttlInput);
      await user.keyboard('{Control>}a{/Control}3');
      await user.click(switchNearText('Expanded view'));

      await waitFor(() => {
        expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ pr_cache_ttl_minutes: 5 }));
        expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ pr_expanded_view: true }));
      });
    }, 15000);

    it('covers software update toggles and manual update outcomes', async () => {
      const user = userEvent.setup();
      renderSettings();

      await user.click(await screen.findByText('Updates'));
      await user.click(switchNearText('Auto-update'));
      await user.click(switchNearText('Auto-reload after update'));

      apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version: '9.9.9' });
      await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
      expect(await screen.findByText('Updated to 9.9.9. Reloading...')).toBeInTheDocument();

      apiMock.forceUpdate.mockResolvedValueOnce({ status: 'noop', version: '9.9.9' });
      await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
      expect(await screen.findByText('Already up to date.')).toBeInTheDocument();

      apiMock.forceUpdate.mockRejectedValueOnce(new Error('network down'));
      await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
      expect(await screen.findByText('network down')).toBeInTheDocument();
      expect(autoReloadMock.setAutoReloadEnabled).toHaveBeenCalledWith(false);
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ auto_update: false });
    }, 15000);

    // Both cases assert the same property: every deferred reload timer this
    // component schedules is cleared before the component goes away.
    //
    // These used to prove that by unmounting and then sleeping 2.5s of real time
    // before asserting `reload` had not been called. That was slow (5s of pure
    // waiting) and, worse, it was the weaker claim: a sleep can only ever show
    // the timer had not fired *yet*, never that it cannot fire. It also made the
    // result a function of how loaded the machine was, which is exactly how a
    // suite acquires a timeout that reproduces only in CI.
    //
    // Recording the ids instead turns the frequency question into a structural
    // one, and answers it in milliseconds: the 2s reload timers are identified
    // as they are scheduled, and unmount must have cleared all of them. The
    // count of scheduled timers is asserted too, so a component that quietly
    // stopped scheduling would fail here rather than pass vacuously.
    it.each([
      { label: 'on unmount so it cannot fire into a torn-down document', updates: ['9.9.9'] },
      { label: 'for every run of the re-entrant handler, not just the most recent', updates: ['9.9.9', '9.9.10'] },
    ])('clears the deferred reload timer $label', async ({ updates }) => {
      const RELOAD_DELAY_MS = 2000;
      const scheduled = new Set<unknown>();
      const cleared = new Set<unknown>();

      // Delegate to the real implementations: userEvent and RTL both schedule
      // their own timers through these, so replacing rather than wrapping them
      // would change the behaviour under test.
      const realSetTimeout = globalThis.setTimeout;
      const realClearTimeout = globalThis.clearTimeout;
      const setTimeoutSpy = vi
        .spyOn(globalThis, 'setTimeout')
        .mockImplementation(((handler: TimerHandler, timeout?: number, ...args: unknown[]) => {
          const id = realSetTimeout(handler as () => void, timeout, ...args);
          if (timeout === RELOAD_DELAY_MS) scheduled.add(id);
          return id;
        }) as typeof globalThis.setTimeout);
      const clearTimeoutSpy = vi
        .spyOn(globalThis, 'clearTimeout')
        .mockImplementation(((id?: ReturnType<typeof setTimeout>) => {
          cleared.add(id);
          realClearTimeout(id);
        }) as typeof globalThis.clearTimeout);

      const user = userEvent.setup();
      const reloadSpy = vi.fn();
      const originalLocation = globalThis.location;
      Object.defineProperty(globalThis, 'location', {
        configurable: true,
        value: { ...originalLocation, reload: reloadSpy },
      });

      try {
        const { unmount } = renderSettings();
        await user.click(await screen.findByText('Updates'));

        // `finally { setUpdating(false) }` re-enables the button while the first
        // timer is still pending, so the handler is re-entrant and a second run
        // must not overwrite the ref and strand its predecessor past unmount.
        for (const version of updates) {
          apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version });
          await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
          expect(await screen.findByText(`Updated to ${version}. Reloading...`)).toBeInTheDocument();
        }

        // Fails if the component ever stops scheduling, so the clearing
        // assertion below cannot be satisfied by an empty set.
        expect(scheduled.size).toBe(updates.length);

        unmount();

        expect([...scheduled].filter((id) => !cleared.has(id))).toEqual([]);
        expect(reloadSpy).not.toHaveBeenCalled();
      } finally {
        setTimeoutSpy.mockRestore();
        clearTimeoutSpy.mockRestore();
        Object.defineProperty(globalThis, 'location', {
          configurable: true,
          value: originalLocation,
        });
      }
    });

    it('reloads after an update only once the server reports the new version', async () => {
      const versions = [new Error('restarting'), '1.0.0', 'v9.9.9'];
      vi.useFakeTimers({ shouldAdvanceTime: true });
      const reloadSpy = vi.fn();
      const originalLocation = globalThis.location;
      Object.defineProperty(globalThis, 'location', {
        configurable: true,
        value: { ...originalLocation, reload: reloadSpy },
      });
      for (const version of versions) {
        if (version instanceof Error) apiMock.getVersion.mockRejectedValueOnce(version);
        else apiMock.getVersion.mockResolvedValueOnce({ version });
      }

      try {
        const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
        renderSettings();
        await user.click(await screen.findByText('Updates'));
        apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version: '9.9.9' });
        await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
        expect(await screen.findByText('Updated to 9.9.9. Reloading...')).toBeInTheDocument();

        // First check after 2s fails, the second sees the old version.
        await vi.advanceTimersByTimeAsync(3000);
        expect(apiMock.getVersion).toHaveBeenCalledTimes(2);
        expect(reloadSpy).not.toHaveBeenCalled();

        await vi.advanceTimersByTimeAsync(1000);
        expect(apiMock.getVersion).toHaveBeenCalledTimes(3);
        expect(reloadSpy).toHaveBeenCalledTimes(1);
      } finally {
        vi.useRealTimers();
        Object.defineProperty(globalThis, 'location', {
          configurable: true,
          value: originalLocation,
        });
      }
    });

    it('renders the notification matrix, toggles a category, and handles permission and save failures', async () => {
      const user = userEvent.setup();
      const requestPermission = vi.fn().mockResolvedValue('granted');
      Object.defineProperty(globalThis, 'Notification', {
        configurable: true,
        value: { permission: 'default', requestPermission },
      });
      const { unmount } = renderSettings();

      await user.click(await screen.findByText('Notifications'));
      expect(await screen.findByText('Enable notifications')).toBeInTheDocument();

      // Toggling a category off is the flag that replaced the broken mutedTypes
      // category push (B1): it must persist categories.<cat>.enabled = false.
      await user.click(screen.getByRole('switch', { name: 'Security notifications' }));
      await waitFor(() => {
        expect(notificationMock.updateNotificationPreferences).toHaveBeenCalledWith(
          expect.objectContaining({
            categories: expect.objectContaining({
              security: expect.objectContaining({ enabled: false }),
            }),
          }),
        );
      });

      // Enabling a category's desktop column without permission prompts the browser.
      await user.click(screen.getByRole('switch', { name: 'Git desktop notifications' }));
      await waitFor(() => expect(requestPermission).toHaveBeenCalled());

      await user.click(switchNearText('Enable notifications'));
      await waitFor(() => {
        expect(notificationMock.updateNotificationPreferences).toHaveBeenCalledWith(expect.objectContaining({ enabled: false }));
      });

      notificationMock.updateNotificationPreferences.mockRejectedValueOnce(new Error('nope'));
      await user.click(screen.getByRole('switch', { name: 'System notifications' }));
      await waitFor(() => expect(notificationMock.updateNotificationPreferences).toHaveBeenCalled());

      unmount();
    }, 20000);
  });

  it('describes version resolution order', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));

    const commandName = await screen.findByText('gol repo-version');
    expect(commandName.closest('p')).toHaveTextContent(
      'Display the resolved repo version (from version.yaml, falling back to gol repo-version) on each card',
    );
  });
});

describe('getAgentCli', () => {
  it.each([
    { name: 'defaults to claude when unset', cfg: {}, expected: 'claude' },
    { name: 'defaults to claude without a config', cfg: null, expected: 'claude' },
    { name: 'honours copilot', cfg: { agent_cli: 'copilot' as const }, expected: 'copilot' },
    { name: 'treats an unknown value as claude', cfg: { agent_cli: 'cursor' as never }, expected: 'claude' },
  ])('$name', ({ cfg, expected }) => {
    expect(getAgentCli(cfg)).toBe(expected);
  });
});

describe('buildClaudeModelOptions', () => {
  it('offers the CLI default first and the known aliases', () => {
    expect(buildClaudeModelOptions('default').map((m) => m.id)).toEqual(['default', 'opus', 'sonnet', 'haiku']);
  });

  it('keeps a hand-edited model id selectable', () => {
    expect(buildClaudeModelOptions('claude-custom-9')).toContainEqual({ id: 'claude-custom-9', name: 'claude-custom-9' });
  });
});

describe('SettingsContent — AI CLI selector', () => {
  const claudeConfig = { ...baseConfig, agent_cli: 'claude' as const };

  beforeEach(() => {
    setupMocks(claudeConfig);
  });

  it('defaults to Claude, offers its models, and never probes the Copilot CLI', async () => {
    renderSettings();

    const cli = await screen.findByLabelText('AI CLI');
    await waitFor(() => expect(cli).toHaveValue('claude'));
    expect(within(cli).getAllByRole('option').map((o) => o.textContent)).toEqual(['Claude', 'GitHub Copilot']);
    expect(screen.getByLabelText('Claude Model')).toHaveValue('default');
    expect(screen.queryByLabelText('Copilot Model')).not.toBeInTheDocument();
    expect(apiMock.getCopilotModels).not.toHaveBeenCalled();
  });

  it('persists the chosen Claude model', async () => {
    const user = userEvent.setup();
    renderSettings();

    const model = await screen.findByLabelText('Claude Model');
    await user.selectOptions(model, 'opus');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ claude: { model: 'opus' } }));
    await waitFor(() => expect(screen.getByLabelText('Claude Model')).toHaveValue('opus'));
  });

  it('switches to Copilot and swaps in its model field', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.selectOptions(await screen.findByLabelText('AI CLI'), 'copilot');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ agent_cli: 'copilot' }));
    expect(await screen.findByLabelText('Copilot Model')).toBeInTheDocument();
    expect(screen.queryByLabelText('Claude Model')).not.toBeInTheDocument();
    await waitFor(() => expect(apiMock.getCopilotModels).toHaveBeenCalled());
  });

  it('switches back to Claude from Copilot', async () => {
    setupMocks();
    const user = userEvent.setup();
    renderSettings();

    await screen.findByLabelText('Copilot Model');
    await user.selectOptions(screen.getByLabelText('AI CLI'), 'claude');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ agent_cli: 'claude' }));
    expect(await screen.findByLabelText('Claude Model')).toBeInTheDocument();
  });
});

describe('SettingsContent — optional cluster settings', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('hides the cluster poll interval while the clusters aspect is disabled', async () => {
    renderSettings();

    await screen.findByLabelText('AI CLI');
    expect(screen.queryByLabelText('Cluster Poll Interval')).not.toBeInTheDocument();
  });

  it('shows and saves the cluster poll interval once the aspect is enabled', async () => {
    renderSettings({ clustersEnabled: true });

    const slider = await screen.findByLabelText('Cluster Poll Interval');
    fireEvent.change(slider, { target: { value: '600' } });

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ cluster_poll_interval: 600 }));
  });
});

describe('buildCopilotModelOptions', () => {
  const offered = [
    { id: 'auto', name: 'Auto' },
    { id: 'claude-opus-5', name: 'Claude Opus 5' },
  ];

  it.each([
    { name: 'returns nothing when discovery produced no models', models: [], current: 'auto', expected: [] },
    { name: 'renders the offered models untouched', models: offered, current: 'auto', expected: offered },
    { name: 'does not invent an auto entry the backend omitted', models: [{ id: 'gpt-5.6-sol', name: 'GPT-5.6 Sol' }], current: 'gpt-5.6-sol', expected: [{ id: 'gpt-5.6-sol', name: 'GPT-5.6 Sol' }] },
    {
      name: 'appends a saved model that is no longer offered, flagged as unavailable',
      models: offered,
      current: 'claude-opus-4.6',
      expected: [...offered, { id: 'claude-opus-4.6', name: 'claude-opus-4.6 (unavailable)' }],
    },
  ])('$name', ({ models, current, expected }) => {
    expect(buildCopilotModelOptions(models, current)).toEqual(expected);
  });
});

describe('isCopilotModelStale', () => {
  const models = [
    { id: 'auto', name: 'Auto' },
    { id: 'claude-opus-5', name: 'Claude Opus 5' },
  ];

  it.each([
    { name: 'is false when the models could not be loaded', response: null, current: 'auto', expected: false },
    { name: 'is false when the backend did not correct anything', response: { models, configured: 'auto', resolved: 'auto', corrected: false, source: 'cli' }, current: 'auto', expected: false },
    { name: 'is false when the corrected model is still offered', response: { models, configured: 'claude-opus-5', resolved: 'claude-opus-5', corrected: true, source: 'cli' }, current: 'claude-opus-5', expected: false },
    { name: 'is true when the saved model is retired', response: { models, configured: 'claude-opus-4.6', resolved: 'claude-opus-5', corrected: true, source: 'cli' }, current: 'claude-opus-4.6', expected: true },
  ])('$name', ({ response, current, expected }) => {
    expect(isCopilotModelStale(response, current)).toBe(expected);
  });
});

describe('getCopilotSourceNotice', () => {
  it.each([
    { name: 'stays silent for the live CLI catalogue', source: 'cli', expected: null },
    { name: 'stays silent when the source is missing', source: undefined, expected: null },
    { name: 'explains an expired cache', source: 'stale', expected: 'The Copilot CLI is not responding — showing your last known model list, which may be out of date.' },
    { name: 'explains the built-in list', source: 'fallback', expected: 'Could not read the model list from the Copilot CLI — showing a built-in list.' },
    { name: 'falls back to a generic warning for an unknown source', source: 'future-source', expected: 'This model list did not come from the Copilot CLI and may be out of date.' },
  ])('$name', ({ source, expected }) => {
    expect(getCopilotSourceNotice(source)).toBe(expected);
  });
});

describe('SettingsContent — Copilot model selector', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('renders the fetched models and persists the chosen one', async () => {
    const user = userEvent.setup();
    renderSettings();

    const select = await findCopilotModelSelect();
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Auto',
      'Claude Sonnet 5',
      'Claude Opus 5',
    ]);
    expect(screen.getByText(/Fix CVEs/)).toBeInTheDocument();

    await user.selectOptions(select, 'claude-sonnet-5');

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'claude-sonnet-5' } });
    });
  });

  it('falls back to a text input when the model list cannot be fetched', async () => {
    apiMock.getCopilotModels.mockRejectedValue(new Error('copilot cli missing'));
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'gpt-5.6-sol' } });
    });
  });

  it('falls back to a text input when the model list is empty and defaults a blank entry to the default model', async () => {
    apiMock.getCopilotModels.mockResolvedValue({ models: [], configured: 'claude-opus-5', resolved: 'claude-opus-5', corrected: false, source: 'fallback' });
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'claude-opus-5' } });
    });
  });

  it('warns that a retired saved model was auto-corrected', async () => {
    setupMocks({ ...baseConfig, copilot: { model: 'claude-opus-4.6' } });
    apiMock.getCopilotModels.mockResolvedValue({
      models: [{ id: 'auto', name: 'Auto' }, { id: 'claude-opus-5', name: 'Claude Opus 5' }],
      configured: 'claude-opus-4.6',
      resolved: 'claude-opus-5',
      corrected: true,
      source: 'cli',
    });
    renderSettings();

    const select = await screen.findByLabelText('Copilot Model');
    await waitFor(() => expect((select as HTMLSelectElement).value).toBe('claude-opus-4.6'));
    expect(
      await screen.findByText('claude-opus-4.6 is no longer available — claude-opus-5 will be used instead.'),
    ).toBeInTheDocument();
  });

  it.each([
    {
      name: 'shows no source notice for a live CLI catalogue',
      source: 'cli',
      notice: null,
    },
    {
      name: 'warns that the model list is served from an expired cache',
      source: 'stale',
      notice: 'The Copilot CLI is not responding — showing your last known model list, which may be out of date.',
    },
    {
      name: 'hints when the model list did not come from the Copilot CLI',
      source: 'fallback',
      notice: 'Could not read the model list from the Copilot CLI — showing a built-in list.',
    },
    {
      name: 'warns generically for an unknown source',
      source: 'something-new',
      notice: 'This model list did not come from the Copilot CLI and may be out of date.',
    },
  ])('$name', async ({ source, notice }) => {
    apiMock.getCopilotModels.mockResolvedValue({
      models: [{ id: 'auto', name: 'Auto' }, { id: 'claude-opus-5', name: 'Claude Opus 5' }],
      configured: 'auto',
      resolved: 'auto',
      corrected: false,
      source,
    });
    renderSettings();

    await screen.findByLabelText('Copilot Model');

    if (notice) {
      expect(await screen.findByText(notice)).toBeInTheDocument();
    } else {
      expect(screen.queryByText(/Copilot CLI is not responding|showing a built-in list|may be out of date/)).not.toBeInTheDocument();
    }
  });
});

describe('SettingsContent — Copilot model free-text normalization', () => {
  beforeEach(() => {
    setupMocks();
    apiMock.getCopilotModels.mockRejectedValue(new Error('copilot cli missing'));
  });

  function mockNormalizedSave(persisted: string) {
    apiMock.updateConfig.mockImplementation((patch: Record<string, unknown>) =>
      Promise.resolve({ ...baseConfig, ...patch, copilot: { model: persisted } }),
    );
  }

  it.each([
    { name: 'adopts the default when the field is left blank', typed: '', persisted: 'claude-opus-5', expectedSent: 'claude-opus-5' },
    { name: 'adopts the model the backend substituted for an unknown id', typed: 'made-up-model', persisted: 'claude-opus-5', expectedSent: 'made-up-model' },
    { name: 'leaves a valid model untouched', typed: 'gpt-5.6-sol', persisted: 'gpt-5.6-sol', expectedSent: 'gpt-5.6-sol' },
    { name: 'trims surrounding whitespace before saving and adopts the stored value', typed: '  gpt-5.6-sol  ', persisted: 'gpt-5.6-sol', expectedSent: 'gpt-5.6-sol' },
  ])('$name', async ({ typed, persisted, expectedSent }) => {
    mockNormalizedSave(persisted);
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    if (typed) await user.type(input, typed);
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: expectedSent } });
    });
    await waitFor(() => {
      expect((input as HTMLInputElement).value).toBe(persisted);
    });
  });

  it('keeps the typed value when the save fails', async () => {
    apiMock.updateConfig.mockRejectedValue(new Error('disk full'));
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'gpt-5.6-sol' } });
    });
    expect((input as HTMLInputElement).value).toBe('gpt-5.6-sol');
  });

  it('does not clobber a value typed while the save is still in flight', async () => {
    let resolveSave: (cfg: Record<string, unknown>) => void = () => {};
    apiMock.updateConfig.mockImplementation(
      () => new Promise<Record<string, unknown>>((resolve) => { resolveSave = resolve; }),
    );
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    await user.clear(input);
    await user.type(input, 'made-up-model');
    await user.tab();

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalled());

    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');

    resolveSave({ ...baseConfig, copilot: { model: 'claude-opus-5' } });

    await waitFor(() => {
      expect((input as HTMLInputElement).value).toBe('gpt-5.6-sol');
    });
  });

  it('adopts the persisted model chosen from the select', async () => {
    apiMock.getCopilotModels.mockResolvedValue(copilotModelsResponse);
    mockNormalizedSave('claude-opus-5');
    const user = userEvent.setup();
    renderSettings();

    const select = await findCopilotModelSelect();
    await user.selectOptions(select, 'claude-sonnet-5');

    await waitFor(() => {
      expect((select as HTMLSelectElement).value).toBe('claude-opus-5');
    });
  });
});

describe('SettingsContent — search', () => {
  beforeEach(() => {
    setupMocks();
  });

  const isShown = (element: HTMLElement) => element.closest(`[${HIDDEN_ATTR}]`) === null;
  const headings = () =>
    screen.queryAllByRole('heading', { level: 2 }).filter(isShown).map((h) => h.textContent);

  it.each([
    { query: 'server port', found: 'Server Port', sections: ['General'] },
    { query: 'SCAN ROOTS', found: 'Scan Roots', sections: ['Repositories'] },
    { query: 'compact density', found: 'Compact density', sections: ['Appearance'] },
    { query: 'constellation flare', found: 'Constellation Flare', sections: ['Appearance'] },
    { query: 'jagged arcs', found: 'Chain Lightning', sections: ['Appearance'] },
    { query: 'show version', found: 'Show version', sections: ['Appearance'] },
    { query: 'card labels', found: 'Card labels', sections: ['Appearance'] },
    { query: 'target branch', found: 'Target Branch', sections: ['Pull Requests'] },
    { query: 'auto-reload', found: 'Auto-reload after update', sections: ['Updates'] },
    { query: 'collapse repeats', found: 'Collapse repeats', sections: ['Notifications'] },
    { query: 'interval', found: 'Cluster Poll Interval', sections: ['General', 'Pull Requests'] },
  ])('finds "$query" under $sections', async ({ query, found, sections }) => {
    renderSettings({ searchQuery: query, clustersEnabled: true });

    await waitFor(() => expect(headings()).toEqual(sections));
    expect(screen.getAllByText(found).some(isShown)).toBe(true);
    // The rows are unhidden in the DOM before React re-renders the empty state.
    await waitFor(() => expect(screen.queryByText(/No settings match/)).not.toBeInTheDocument());
  });

  it('hides the rows that do not match and the rail', async () => {
    const view = renderSettings({ searchQuery: 'server port' });

    await waitFor(() => expect(isShown(screen.getByText('Server Port'))).toBe(true));
    expect(isShown(screen.getByText('Terminal Emulator'))).toBe(false);
    expect(view.container.querySelector('[role="tablist"]')?.parentElement).toHaveClass('hidden');
  });

  it('shows an empty state when nothing matches', async () => {
    renderSettings({ searchQuery: 'zzzz' });

    expect(await screen.findByText(/No settings match/)).toHaveTextContent('zzzz');
    expect(headings()).toEqual([]);
  });

  it('opens collapsed sections without remembering them as open', async () => {
    const user = userEvent.setup();
    const view = renderSettings({ searchQuery: 'glyph' });
    const trigger = await screen.findByRole('button', { name: 'Background Animation' });

    await user.click(trigger);
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(localStorage.getItem('arcanum-appearance-section-animation')).toBeNull();

    view.search('');
    await user.click(screen.getByRole('tab', { name: 'Appearance' }));
    expect(screen.getByRole('button', { name: 'Background Animation' })).toHaveAttribute('aria-expanded', 'false');
  });

  it('restores the selected section when the query is cleared, keeping unsaved input', async () => {
    const user = userEvent.setup();
    const view = renderSettings();
    await user.click(await screen.findByRole('tab', { name: 'Repositories' }));
    const input = screen.getByLabelText('Scan Roots');
    await user.type(input, '/half/typed');

    view.search('server port');
    await waitFor(() => expect(isShown(screen.getByText('Server Port'))).toBe(true));
    view.search('');

    await waitFor(() => expect(screen.queryByText('Server Port')).not.toBeInTheDocument());
    expect(screen.getByRole('tab', { name: 'Repositories' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByLabelText('Scan Roots')).toBe(input);
    expect(input).toHaveValue('/half/typed');
    expect(view.container.querySelector(`[${HIDDEN_ATTR}]`)).toBeNull();
  });
});

describe('SettingsContent — automatic worktree clean-up', () => {
  it('is off unless configured, warns about ignored files and saves the toggle', async () => {
    setupMocks();
    const user = userEvent.setup();
    renderSettings();

    const toggle = await screen.findByRole('switch', { name: 'Remove stale worktrees automatically' });
    expect(toggle).not.toBeChecked();
    expect(screen.getByText(/takes its git-ignored files/)).toBeInTheDocument();
    await user.click(toggle);
    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ worktree_auto_prune: true }));
    await waitFor(() => expect(toggle).toBeChecked());
  });
});
