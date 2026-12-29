import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Repository } from '../components/RepoCard';
import type { SkinId } from '../skins/registry';
import { RepositoriesView } from './RepositoriesView';
import { SYNC_ALL_LIMIT } from './useRepoGlobalActions';
import { useRepoWorkspace } from './useRepoWorkspace';

const apiMock = vi.hoisted(() => ({
  listRepos: vi.fn(),
  getConfig: vi.fn(),
  getCantrips: vi.fn(),
  getRefreshStatus: vi.fn(),
  listRunes: vi.fn(),
  listAspects: vi.fn(),
  updateConfig: vi.fn(),
  pullRepo: vi.fn(),
  syncRepo: vi.fn(),
}));
const look = vi.hoisted(() => ({ skin: 'ledger' as SkinId }));
const cardRenders = vi.hoisted(() => ({ byRepo: new Map<string, number>() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn(), loading: vi.fn(() => 'progress') },
}));
vi.mock('../hooks/useLiveRefresh', () => ({ useLiveRefresh: vi.fn() }));
vi.mock('../shell/ShellContext', () => ({
  useTopbar: vi.fn(),
  TopbarActions: (props: any) => props.children,
}));
vi.mock('../context/PRBadgesContext', () => ({ PRBadgesProvider: (props: any) => props.children }));
vi.mock('../components/PRBadge', () => ({ PRBadge: () => null }));
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS[look.skin] };
});
// Both cards draw this menu, and nothing else re-renders it: one call is one render of a card.
vi.mock('../components/CantripMenu', () => ({
  CantripMenu: ({ repoId }: { repoId: string }) => {
    cardRenders.byRepo.set(repoId, (cardRenders.byRepo.get(repoId) ?? 0) + 1);
    return null;
  },
}));

const REPO_COUNT = 20;
/** A card renders once when its action starts and once when it ends. */
const RENDERS_PER_ACTION = 2;
const PULL = 'Git pull';
const SORT_KEY = 'arcanum-sort';

function repo(position: number, overrides: Partial<Repository> = {}): Repository {
  const id = `r${String(position).padStart(2, '0')}`;
  return {
    id,
    name: id,
    path: `/x/${id}`,
    branch: 'main',
    status: 'behind',
    lastCommit: 'abc123',
    lastPull: 'just now',
    ahead: 0,
    behind: 1,
    uncommittedChanges: 0,
    isGitHub: true,
    hasGolem: false,
    remoteUrl: '',
    remoteProtocol: 'ssh',
    ...overrides,
  };
}

const repos = Array.from({ length: REPO_COUNT }, (_, i) => repo(i));
const clean = (id: string): Repository => ({ ...repos.find((r) => r.id === id)!, status: 'clean', behind: 0 });

function Dashboard() {
  const ws = useRepoWorkspace('');
  return <RepositoriesView ws={ws} />;
}

async function renderDashboard() {
  render(
    <DndProvider backend={HTML5Backend}>
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>
    </DndProvider>,
  );
  await waitFor(() => expect(screen.getAllByRole('button', { name: PULL })).toHaveLength(REPO_COUNT), { timeout: 5000 });
  await act(async () => {});
  cardRenders.byRepo.clear();
}

const totalRenders = () => [...cardRenders.byRepo.values()].reduce((sum, count) => sum + count, 0);

/** Answers the syncs one at a time, as a server does, and returns the most that ran at once. */
async function syncAllOneByOne(): Promise<number> {
  const running: (() => void)[] = [];
  let most = 0;
  apiMock.syncRepo.mockImplementation((id: string) => new Promise((resolve) => {
    running.push(() => resolve({ result: { status: 'synced', detail: 'ok' }, repo: clean(id) }));
    most = Math.max(most, running.length);
  }));
  await act(async () => { fireEvent.click(screen.getByRole('button', { name: /Sync All/ })); });
  while (running.length > 0) {
    const finish = running.shift()!;
    await act(async () => finish());
  }
  return most;
}

beforeEach(() => {
  vi.clearAllMocks();
  cardRenders.byRepo.clear();
  localStorage.setItem(SORT_KEY, 'name');
  apiMock.listRepos.mockResolvedValue(repos);
  apiMock.getConfig.mockResolvedValue({});
  apiMock.getCantrips.mockResolvedValue({});
  apiMock.getRefreshStatus.mockResolvedValue(null);
  apiMock.listRunes.mockResolvedValue({ runes: [] });
  apiMock.listAspects.mockResolvedValue({ aspects: [] });
  apiMock.updateConfig.mockResolvedValue(undefined);
});

describe.each(['ledger', 'tarot'] as const)('repository card renders (%s)', (skin) => {
  beforeEach(() => { look.skin = skin; });

  it('renders only the card whose repository was pulled', async () => {
    apiMock.pullRepo.mockResolvedValue(clean('r03'));
    await renderDashboard();

    await act(async () => { fireEvent.click(screen.getAllByRole('button', { name: PULL })[3]); });

    expect(apiMock.pullRepo).toHaveBeenCalledWith('r03');
    expect([...cardRenders.byRepo]).toEqual([['r03', RENDERS_PER_ACTION]]);
  });

  it('renders each card twice while all are synced', async () => {
    await renderDashboard();

    await syncAllOneByOne();

    expect(apiMock.syncRepo).toHaveBeenCalledTimes(REPO_COUNT);
    expect(totalRenders()).toBe(REPO_COUNT * RENDERS_PER_ACTION);
  });

  it('syncs a few repositories at a time', async () => {
    await renderDashboard();

    expect(await syncAllOneByOne()).toBe(SYNC_ALL_LIMIT);
  });

  it('does not render the cards that only moved', async () => {
    localStorage.setItem(SORT_KEY, 'attention');
    await renderDashboard();
    const order = () => [...document.querySelectorAll('[data-repo-card]')].map((card) => card.getAttribute('data-repo-card'));
    const before = order();

    // A pulled repository needs no attention any more, so it moves to the end.
    apiMock.pullRepo.mockResolvedValue(clean('r00'));
    await act(async () => { fireEvent.click(screen.getAllByRole('button', { name: PULL })[0]); });

    expect(order()).toEqual([...before.slice(1), 'r00']);
    expect([...cardRenders.byRepo]).toEqual([['r00', RENDERS_PER_ACTION]]);
  });

  it('renders each card twice while all are synced and sorted again', async () => {
    localStorage.setItem(SORT_KEY, 'attention');
    await renderDashboard();

    await syncAllOneByOne();

    expect(totalRenders()).toBe(REPO_COUNT * RENDERS_PER_ACTION);
  });
});

it('renumbers the Tarot cards that moved', async () => {
  look.skin = 'tarot';
  localStorage.setItem(SORT_KEY, 'attention');
  await renderDashboard();

  apiMock.pullRepo.mockResolvedValue(clean('r00'));
  await act(async () => { fireEvent.click(screen.getAllByRole('button', { name: PULL })[0]); });

  const cards = [...document.querySelectorAll('[data-repo-card]')];
  expect(within(cards[0] as HTMLElement).getAllByText('I')).toHaveLength(2);
  expect(within(cards.at(-1) as HTMLElement).getAllByText('XX')).toHaveLength(2);
});
