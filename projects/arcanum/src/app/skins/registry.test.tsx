import { Suspense, type ComponentType } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { LayoutDashboard } from 'lucide-react';
import { Tabs } from '@loom/ui/tabs';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { THEME_IDS } from '../lib/themes';
import { DEFAULT_DISPLAY_FIELDS } from '../components/pr/PRRows';
import { EMPTY_CACHE } from '../components/cluster/types';
import { FIXTURE_FAMILIARS } from './fixtureFamiliars';
import { FIXTURE_INSTRUCTIONS } from './fixtureInstructions';
import { LAZY_LOAD_TEST_MS, LAZY_LOAD_WAIT } from './lazyLoadWait';
import { FIXTURE_PR } from './fixturePR';
import { FIXTURE_REPO as REPO } from './fixtureRepo';
import { DEFAULT_SKIN_ID, SKINS, isSkinId, resolveSkin, resolveSlot, type SkinId } from './registry';
import type { SlotName, SlotProps } from './slots';

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const FIXTURE_CLUSTER = { name: 'fixture-cluster', kubeContext: '', registries: [] };

/** Props every presenter must render with; a new slot needs an entry to compile. */
const FIXTURES: SlotProps = {
  repoCard: { repo: REPO, index: 0, ordinal: 1, onAction: () => {}, moveRepo: () => {} },
  deckSummary: { repositoryCount: 7, pinnedCount: 2, refreshStatus: null },
  pullRequestList: {
    prs: [FIXTURE_PR],
    totalCount: 1,
    loading: false,
    error: '',
    displayFields: DEFAULT_DISPLAY_FIELDS,
    expandedView: false,
    layout: 'current',
    isMine: () => true,
    hideFailing: false,
    onToggleHideFailing: () => {},
    hasDependabot: false,
    dependabotOnly: false,
    onToggleDependabotOnly: () => {},
    isSelected: () => false,
    selectedCount: 0,
    onToggle: () => {},
    bulkLoading: false,
    onBulkAction: () => {},
    onRefresh: () => {},
    onRetry: () => {},
  },
  familiarList: {
    rows: FIXTURE_FAMILIARS.rows,
    unattached: FIXTURE_FAMILIARS.unattached,
    allRows: [...FIXTURE_FAMILIARS.rows, ...FIXTURE_FAMILIARS.unattached],
    groupBy: 'state',
    totalCount: FIXTURE_FAMILIARS.rows.length,
    available: true,
    loading: false,
    error: '',
    onRetry: () => {},
    actions: { onOpenTerminal: () => {}, onOpenSession: () => {}, onOpen: () => {}, onCopyPath: () => {}, onRemove: () => {}, onRemoveMany: () => Promise.resolve(undefined), onPrune: () => {} },
    onSelect: () => {},
    collapsed: new Set(),
    onToggleMark: () => {}, onMarkRange: () => {}, onToggleCollapsed: () => {},
    wide: false,
  },
  familiarStateFilter: { rows: FIXTURE_FAMILIARS.rows, selected: null, onSelect: () => {} },
  jobFilter: { jobs: [], selected: 'all', onSelect: () => {} },
  instructionKindFilter: { findings: FIXTURE_INSTRUCTIONS.findings, selected: null, onSelect: () => {} },
  clusterOverview: {
    cache: EMPTY_CACHE,
    onNavigate: () => {},
    clusters: [FIXTURE_CLUSTER],
    activeCluster: FIXTURE_CLUSTER.name,
    activeClusterData: FIXTURE_CLUSTER,
    onSwitchCluster: () => {},
    onSwitchContext: () => {},
    running: false,
  },
  codexCatalog: {
    section: 'runes',
    runes: [{ name: REPO.name, version: '1.0.0', shortDescription: '', enabled: true, locked: false }],
    busy: null,
    onToggle: () => {},
    onRemove: () => {},
  },
  golemStats: {
    summary: {
      days: 30,
      runs: 0,
      passRate: 0,
      totalSeconds: 0,
      typicalSeconds: 0,
      latest: [],
      longestSeconds: 0,
      latestFailed: 0,
      slowest: [],
      failsMost: [],
      achievements: [{ id: 'fixture', title: REPO.name, description: '', earned: true, progress: 1 }],
    },
    achievementsHref: '/achievements',
  },
  achievementList: { achievements: [{ id: 'fixture', title: REPO.name, description: '', earned: true, progress: 1 }], selected: null, onSelect: () => {}, compact: true },
  dock: { destinationContext: { installedPlugins: [] } },
  secondaryRail: { items: [{ id: 'overview', label: 'Overview', icon: LayoutDashboard }], 'aria-label': 'Sections' },
};

/** Text or tooltip each presenter must show from its fixture. */
const EXPECTED: Record<SlotName, string | RegExp> = {
  repoCard: REPO.name,
  pullRequestList: REPO.name,
  deckSummary: 'Repositories',
  familiarList: 'Choose a default theme',
  familiarStateFilter: /^Needs you/,
  instructionKindFilter: /^Broken/,
  jobFilter: /^Running/,
  clusterOverview: FIXTURE_CLUSTER.name,
  codexCatalog: REPO.name,
  golemStats: '1 of 1 earned',
  achievementList: REPO.name,
  dock: 'Codex',
  secondaryRail: 'Overview',
};

/** Slots a skin deliberately leaves empty. */
const EMPTY_SLOTS: Partial<Record<SkinId, SlotName[]>> = { ledger: ['deckSummary'] };
const LOADING = 'loading';
const SERVER_SKIN_ID = /^[a-z][a-z0-9-]{0,31}$/;

const SLOT_NAMES = Object.keys(FIXTURES) as SlotName[];
const SKIN_LIST = Object.values(SKINS);

describe('skin registry', () => {
  afterEach(() => localStorage.clear());

  it.each(SKIN_LIST)('$id is registered under its own id with a real theme', (skin) => {
    expect(SKINS[skin.id]).toBe(skin);
    // The server treats any other id as unset: see skinIDPattern in internal/config/appearance.go.
    expect(skin.id).toMatch(SERVER_SKIN_ID);
    expect(skin.label).not.toBe('');
    expect(skin.description).not.toBe('');
    expect(THEME_IDS).toContain(skin.defaultTheme);
  });

  it.each(SKIN_LIST.flatMap((skin) => SLOT_NAMES.map((slot) => ({ id: skin.id, skin, slot }))))(
    '$id renders its $slot presenter with fixture props',
    async ({ skin, slot }) => {
      const Presenter = resolveSlot(skin, slot) as unknown as ComponentType<object>;
      const { container } = render(
        <DndProvider backend={HTML5Backend}>
          <MemoryRouter>
            <Tabs defaultValue="overview">
              <Suspense fallback={LOADING}>
                <Presenter {...(FIXTURES[slot] as object)} />
              </Suspense>
            </Tabs>
          </MemoryRouter>
        </DndProvider>,
      );
      if (EMPTY_SLOTS[skin.id]?.includes(slot)) {
        // The only element left is the tabs root that the rail needs.
        await waitFor(() => expect(container.firstElementChild).toBeEmptyDOMElement(), LAZY_LOAD_WAIT);
        return;
      }
      // Icon-only controls show their name as a tooltip.
      await waitFor(
        () => expect(screen.queryByText(EXPECTED[slot]) ?? screen.getByTitle(EXPECTED[slot])).toBeInTheDocument(),
        LAZY_LOAD_WAIT,
      );
    },
    LAZY_LOAD_TEST_MS,
  );

  it.each([
    ['ledger', 'ledger'],
    ['tarot', 'tarot'],
    ['grimoire', DEFAULT_SKIN_ID],
    ['toString', DEFAULT_SKIN_ID],
    ['', DEFAULT_SKIN_ID],
    [undefined, DEFAULT_SKIN_ID],
  ])('resolves %j to %s', (value, want) => {
    expect(resolveSkin(value).id).toBe(want);
    expect(isSkinId(value)).toBe(value === want);
  });

  it.each(SKIN_LIST)('$id declares its own pull request list exactly when it has one', (skin) => {
    const own = resolveSlot(skin, 'pullRequestList') !== resolveSlot(SKINS.ledger, 'pullRequestList');
    expect(skin.ownPullRequestList).toBe(own);
  });

  it('pairs each skin with its card, glyphs and theme', () => {
    expect(SKINS.ledger).toMatchObject({ cardStyle: 'ledger', glyphSet: 'classic', defaultTheme: 'tokyo-night' });
    expect(SKINS.tarot).toMatchObject({ cardStyle: 'tarot', glyphSet: 'arcane', defaultTheme: 'arcanum' });
    expect(DEFAULT_SKIN_ID).toBe('tarot');
  });
});
