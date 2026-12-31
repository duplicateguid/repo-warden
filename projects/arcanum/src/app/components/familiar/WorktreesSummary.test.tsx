import { render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { Familiar, RepoWorktree, Session } from '../../api/client';
import type { FamiliarsState } from '../../views/useFamiliars';
import { familiar } from './lineageFixture';
import { plainCounts, SUMMARY_TEXT, WorktreesSummary } from './WorktreesSummary';

const mocks = vi.hoisted(() => ({ listWorktrees: vi.fn(), error: vi.fn(), live: vi.fn() }));

vi.mock('../../api/client', async (original) => ({
  ...(await original<typeof import('../../api/client')>()),
  api: { listWorktrees: mocks.listWorktrees },
}));
vi.mock('sonner', () => ({ toast: { error: mocks.error } }));
vi.mock('../../hooks/useLiveRefresh', () => ({
  useLiveRefresh: (_events: unknown, run: () => void) => mocks.live.mockImplementation(run),
}));

const REPO = 'r1';
const UNAVAILABLE = 'No agent session registry was found on this machine.';

const session: Session = {
  id: 's-1',
  name: 'Tidy the importer',
  cwd: '/srv/demo/app',
  status: 'busy',
  statusSince: '2026-01-12T11:57:00Z',
  startedAt: '2026-01-12T08:00:00Z',
  origin: 'claude-cli',
};

const row = (id: string, state: Familiar['state'], over: Partial<Familiar> = {}): Familiar => ({
  ...familiar({ id, state }),
  repoId: REPO,
  ...over,
});

const stale = { wouldRemove: true };

function main(over: Partial<Familiar> = {}): Familiar {
  const base = row('main', 'resting', { session: { ...session, id: 's-main', status: 'idle' }, ...over });
  return { ...base, worktree: { ...base.worktree!, path: '/srv/demo/app', isMain: true } };
}

const ALL_STATES: Familiar[] = [
  row('asked', 'needs-you', { session }),
  row('busy', 'active', { session: { ...session, id: 's-2' } }),
  main(),
  row('risk', 'at-risk'),
  row('parked', 'parked', { cleanup: { wouldRemove: false } }),
  row('landed', 'landed', { cleanup: stale }),
  row('gone', 'orphaned', { cleanup: stale }),
  // A second session in a worktree already counted, and one that keeps a stale one.
  row('busy', 'active', { id: 'twin', session: { ...session, id: 's-3' } }),
  row('held', 'landed', { session: { ...session, id: 's-4' }, cleanup: stale }),
  row('elsewhere', 'landed', { repoId: 'r2', cleanup: stale }),
];

function state(rows: Familiar[] | null, over: Partial<FamiliarsState> = {}, available = true): FamiliarsState {
  return {
    data: rows && { available, toolFound: true, rows, unattached: [], counts: {} as never },
    toolFound: true,
    loading: false,
    error: '',
    reload: vi.fn(),
    ...over,
  };
}

function show(familiars?: FamiliarsState | null) {
  return render(
    <MemoryRouter>
      <WorktreesSummary repoId={REPO} familiars={familiars} />
    </MemoryRouter>,
  );
}

const worktree = (over: Partial<RepoWorktree>): RepoWorktree => ({
  path: '/srv/demo/app/wt',
  branch: 'feat/tail',
  head: 'abc1234',
  isMain: false,
  isBare: false,
  detached: false,
  locked: false,
  prunable: false,
  merged: false,
  status: 'clean',
  uncommittedChanges: 0,
  ahead: 0,
  behind: 0,
  remoteGone: false,
  ...over,
});

const PLAIN = [
  worktree({ path: '/a', isMain: true }),
  worktree({ path: '/b', merged: true }),
  worktree({ path: '/c', remoteGone: true }),
  worktree({ path: '/d', uncommittedChanges: 2, merged: true }),
  worktree({ path: '/e', status: 'conflict' }),
  worktree({ path: '/f' }),
];

beforeEach(() => {
  vi.clearAllMocks();
  mocks.listWorktrees.mockResolvedValue({ worktrees: PLAIN });
});

describe('WorktreesSummary with Familiars on', () => {
  it('counts the linked worktrees once and every state present, each linking to Familiars', () => {
    show(state(ALL_STATES));

    expect(screen.getByText('Worktrees · 7')).toBeInTheDocument();
    const chips = within(screen.getByRole('group', { name: SUMMARY_TEXT.states })).getAllByRole('link');
    expect(chips.map((chip) => [chip.getAttribute('aria-label'), chip.getAttribute('href')])).toEqual([
      ['Needs you: 1', '/familiars?state=needs-you&repo=r1&group=state'],
      ['Active: 2', '/familiars?state=active&repo=r1&group=state'],
      ['Resting: 1', '/familiars?state=resting&repo=r1&group=state'],
      ['At risk: 1', '/familiars?state=at-risk&repo=r1&group=state'],
      ['Parked: 1', '/familiars?state=parked&repo=r1&group=state'],
      ['Landed: 2', '/familiars?state=landed&repo=r1&group=state'],
      ['Orphaned: 1', '/familiars?state=orphaned&repo=r1&group=state'],
    ]);
    expect(screen.getByRole('link', { name: SUMMARY_TEXT.open })).toHaveAttribute('href', '/familiars?repo=r1');
    expect(mocks.listWorktrees).not.toHaveBeenCalled();
  });

  it('says how many sessions are live, and counts for clean up as Familiars does', () => {
    show(state(ALL_STATES));

    expect(screen.getByText(/5 live sessions/)).toBeInTheDocument();
    // Not the one a session is in, nor another repository's.
    expect(screen.getByRole('link', { name: '2 worktrees can be cleaned up' })).toHaveAttribute('href', '/familiars?repo=r1&group=state');
  });

  it.each([
    { rows: [row('one', 'landed', { cleanup: stale })], sessions: '0 live sessions', cleanUp: '1 worktree can be cleaned up' },
    { rows: [row('one', 'needs-you', { session })], sessions: '1 live session', cleanUp: SUMMARY_TEXT.noCleanUp },
  ])('words $sessions and "$cleanUp"', ({ rows, sessions, cleanUp }) => {
    show(state(rows));
    expect(screen.getByText(new RegExp(sessions))).toHaveTextContent(`${sessions} · ${cleanUp}`);
  });

  it('counts no linked worktree for a session in the main checkout alone', () => {
    show(state([main()]));
    expect(screen.getByText('Worktrees')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Resting: 1' })).toBeInTheDocument();
  });

  const inWorktree = (id: string, path: string, over: Partial<Familiar> = {}): Familiar => {
    const base = row(id, 'active', { session: { ...session, id: `s-${id}` }, ...over });
    return { ...base, worktree: { ...base.worktree!, path } };
  };
  const spare = (id: string, over: Partial<Familiar> = {}) => row(id, 'parked', { nothingToLose: true, ...over });

  it.each([
    {
      what: 'two sessions in one worktree',
      rows: [inWorktree('a', '/wt'), inWorktree('b', '/wt')],
      heading: 'Worktrees · 1',
      label: '2 rows in Familiars',
    },
    {
      what: 'a session in the main checkout',
      rows: [inWorktree('a', '/wt'), main()],
      heading: 'Worktrees · 1',
      label: '2 rows in Familiars',
    },
    { what: 'one row and no linked worktree', rows: [main()], heading: 'Worktrees', label: '1 row in Familiars' },
  ])('labels the chips with their rows for $what', ({ rows, heading, label }) => {
    show(state(rows));

    expect(screen.getByText(heading)).toBeInTheDocument();
    expect(screen.getByText(label)).toBeInTheDocument();
    expect(screen.getByRole('group', { name: SUMMARY_TEXT.states })).toHaveAccessibleDescription(label);
  });

  it('labels no row count when it equals the worktree count', () => {
    show(state([inWorktree('a', '/wt-a'), inWorktree('b', '/wt-b')]));

    expect(screen.getByText('Worktrees · 2')).toBeInTheDocument();
    expect(screen.queryByText(/in Familiars$/, { selector: 'p' })).not.toBeInTheDocument();
    expect(screen.getByRole('group', { name: SUMMARY_TEXT.states })).not.toHaveAttribute('aria-describedby');
  });

  it.each([
    { what: 'one spare parked', rows: [spare('p')], line: '1 parked worktree can be cleaned up' },
    { what: 'two spare parked', rows: [spare('p'), spare('q')], line: '2 parked worktrees can be cleaned up' },
    { what: 'stale and spare parked', rows: [spare('p'), row('l', 'landed', { cleanup: stale })], line: '1 worktree can be cleaned up' },
  ])('links the clean-up of $what', ({ rows, line }) => {
    show(state(rows));
    expect(screen.getByRole('link', { name: line })).toHaveAttribute('href', '/familiars?repo=r1&group=state');
  });

  it.each([
    { what: 'something to lose', rows: [spare('p', { nothingToLose: false })] },
    { what: 'a session', rows: [spare('p', { session })] },
  ])('offers no clean-up of a parked worktree with $what', ({ rows }) => {
    show(state(rows));
    expect(screen.getByText(new RegExp(SUMMARY_TEXT.noCleanUp))).toBeInTheDocument();
  });

  it('shows nothing for a repository without worktrees or sessions', () => {
    const { container } = show(state([row('elsewhere', 'landed', { repoId: 'r2' })]));
    expect(container).toBeEmptyDOMElement();
  });

  it.each([
    { what: 'loading', over: { loading: true }, text: 'Loading worktrees…' },
    { what: 'the load failure', over: { error: 'daemon away' }, text: 'daemon away' },
  ])('says $what before there are rows', ({ over, text }) => {
    show(state(null, over));
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it('counts plainly, with no links, on a machine without a session registry', async () => {
    show(state([], {}, false));

    expect(await screen.findByText(UNAVAILABLE)).toBeInTheDocument();
    expect(screen.getByText('Worktrees · 5')).toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });
});

describe('WorktreesSummary with Familiars off', () => {
  it('counts what git alone says, and links only to the Codex', async () => {
    show(null);

    expect(await screen.findByText('Worktrees · 5')).toBeInTheDocument();
    expect(screen.getAllByRole('listitem').map((item) => item.textContent)).toEqual([
      '2 with uncommitted changes',
      '1 merged',
      '1 branch gone',
      '1 other',
    ]);
    expect(screen.getByText(new RegExp(SUMMARY_TEXT.off))).toBeInTheDocument();
    const links = screen.getAllByRole('link');
    expect(links.map((link) => link.getAttribute('href'))).toEqual(['/codex?aspect=familiars']);
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });

  it('reads the list again on a live event', async () => {
    show(null);
    await screen.findByText('Worktrees · 5');

    mocks.listWorktrees.mockResolvedValueOnce({ worktrees: [worktree({ merged: true })] });
    mocks.live();

    expect(await screen.findByText('Worktrees · 1')).toBeInTheDocument();
  });

  it('shows nothing without a linked worktree', async () => {
    mocks.listWorktrees.mockResolvedValue({ worktrees: [worktree({ isMain: true })] });
    const { container } = show(null);
    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });

  it('reports a list that cannot be read', async () => {
    mocks.listWorktrees.mockRejectedValue(new Error('git failed'));
    show(null);
    await waitFor(() => expect(mocks.error).toHaveBeenCalledWith('Failed to load worktrees: git failed'));
  });

  it('shows nothing while it is not known whether Familiars is on', () => {
    const { container } = show(undefined);
    expect(container).toBeEmptyDOMElement();
    expect(mocks.listWorktrees).not.toHaveBeenCalled();
  });
});

describe('plainCounts', () => {
  it.each([
    { what: 'none', list: [], want: [] },
    { what: 'a new worktree apart from merged ones', list: [worktree({ merged: true, fresh: true })], want: ['1 with no commits yet'] },
    { what: 'a missing directory as other', list: [worktree({ prunable: true })], want: ['1 other'] },
  ])('counts $what', ({ list, want }) => {
    expect(plainCounts(list)).toEqual(want);
  });
});
