import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { api } from '../api/client';
import { ShellProvider, useShell } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FamiliarStateFilter } from '../skins/ledger/FamiliarStateFilter';
import type { FamiliarListProps, FamiliarStateFilterProps, FamiliarsState } from './useFamiliars';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ topbar: vi.fn() }));

vi.mock('../shell/ShellContext', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shell/ShellContext')>()),
  useTopbar: mocks.topbar,
}));
vi.mock('../skins/SkinSlot', () => ({
  SkinSlot: (props: (FamiliarListProps | FamiliarStateFilterProps) & { name: string }) => {
    if (props.name === 'familiarStateFilter') return <FamiliarStateFilter {...(props as FamiliarStateFilterProps)} />;
    const { rows, unattached, allRows, groupBy, totalCount, available } = props as FamiliarListProps;
    return <output data-all-rows={allRows.length}>{[rows.length, unattached.length, groupBy, totalCount, available].join(' ')}</output>;
  },
}));

const state: FamiliarsState = { data: FIXTURE_FAMILIARS, available: true, loading: false, error: '', reload: vi.fn() };

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

/** The shell's search box, and the history controls a test needs. */
function Shell({ to }: Readonly<{ to: string }>) {
  const { searchQuery, setSearchQuery } = useShell();
  const navigate = useNavigate();
  return (
    <>
      <input aria-label="Search" value={searchQuery} onChange={(e) => setSearchQuery(e.target.value)} />
      <button type="button" onClick={() => navigate(to)}>follow</button>
      <button type="button" onClick={() => navigate(-1)}>back</button>
    </>
  );
}

const REPOS = [{ id: 'repo-kite', name: 'paper-kite' }, { id: 'repo-empty', name: 'empty' }];

function renderView(url = '/familiars', familiars = state, to = '/familiars') {
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={['/before', url]} initialIndex={1}>
        <Routes>
          <Route path="/before" element={<p>before</p>} />
          <Route path="/familiars" element={<FamiliarsView familiars={familiars} repos={REPOS} />} />
        </Routes>
        <Search />
        <Shell to={to} />
      </MemoryRouter>
    </ShellProvider>,
  );
}

const searchBox = () => screen.getByRole('textbox', { name: 'Search' });
const url = () => screen.getByTestId('search').textContent;
const pills = () => within(screen.getByRole('group', { name: 'Filter by state' })).getAllByRole('button');
const slot = () => screen.getByRole('status').textContent;

describe('FamiliarsView', () => {
  it('counts each state on its pill and publishes the session count', () => {
    renderView();
    expect(pills().map((p) => p.textContent)).toEqual([
      'All 8', 'Needs you 1', 'Active 2', 'Resting 1', 'At risk 1', 'Parked 1', 'Landed 1', 'Orphaned 1',
    ]);
    expect(slot()).toBe('7 1 lineage 8 true');
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ subtitle: '4 agent sessions' }));
  });

  it.each([
    { url: '/familiars?state=needs-you', pressed: 'Needs you 1', want: '1 0 lineage 8 true' },
    { url: '/familiars?state=active', pressed: 'Active 2', want: '1 1 lineage 8 true' },
    { url: '/familiars?state=bogus', pressed: 'All 8', want: '7 1 lineage 8 true' },
  ])('preselects from $url', ({ url, pressed, want }) => {
    renderView(url);
    expect(screen.getByRole('button', { name: pressed })).toHaveAttribute('aria-pressed', 'true');
    expect(slot()).toBe(want);
  });

  it('keeps the chosen pill in the URL and releases it on a second press', () => {
    renderView();
    fireEvent.click(screen.getByRole('button', { name: 'Parked 1' }));
    expect(screen.getByTestId('search')).toHaveTextContent('?state=parked');
    fireEvent.click(screen.getByRole('button', { name: 'Parked 1' }));
    expect(screen.getByTestId('search')).toHaveTextContent('');
    fireEvent.click(screen.getByRole('button', { name: 'Landed 1' }));
    fireEvent.click(screen.getByRole('button', { name: 'All 8' }));
    expect(slot()).toBe('7 1 lineage 8 true');
  });

  it('shows how old the data is beside the refresh button', () => {
    renderView('/familiars', { ...state, data: { ...FIXTURE_FAMILIARS, sessionsCheckedAt: new Date().toISOString() } });
    expect(screen.getByText(/Sessions checked/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Refresh Familiars' })).toBeEnabled();
  });

  it.each(['State', 'Repository', 'Origin', 'Lineage'])('offers the clean-up of every repository under %s', (name) => {
    renderView('/familiars?state=needs-you');
    fireEvent.click(screen.getByRole('button', { name }));
    expect(screen.getByRole('button', { name: /^Clean up \(\d+\)$/ })).toHaveTextContent('Clean up (2)');
  });

  it.each([
    { name: 'Repository', want: '7 1 repo 8 true' },
    { name: 'Origin', want: '7 1 origin 8 true' },
    { name: 'State', want: '7 1 state 8 true' },
  ])('groups by $name', ({ name, want }) => {
    renderView();
    fireEvent.click(screen.getByRole('button', { name }));
    expect(slot()).toBe(want);
  });

  it('passes every row on, whatever the filters show', () => {
    renderView('/familiars?state=needs-you');
    expect(screen.getByRole('status')).toHaveAttribute('data-all-rows', '8');
  });

  it('writes the topbar search to the URL and clears it again', () => {
    renderView();
    fireEvent.change(searchBox(), { target: { value: 'paper-kite' } });
    expect(slot()).toBe('3 0 lineage 8 true');
    expect(url()).toBe('?q=paper-kite');
    fireEvent.change(searchBox(), { target: { value: '' } });
    expect(url()).toBe('');
    expect(slot()).toBe('7 1 lineage 8 true');
  });

  it('seeds the search box from q and follows it while open', () => {
    renderView('/familiars?q=paper-kite', state, '/familiars?q=lantern');
    expect(searchBox()).toHaveValue('paper-kite');
    expect(slot()).toBe('3 0 lineage 8 true');
    fireEvent.click(screen.getByRole('button', { name: 'follow' }));
    expect(searchBox()).toHaveValue('lantern');
    expect(url()).toBe('?q=lantern');
  });

  it.each([
    { from: '/familiars?group=repo', want: '7 1 repo 8 true' },
    { from: '/familiars?group=state', want: '7 1 state 8 true' },
    { from: '/familiars?group=lineage&state=needs-you', want: '1 0 lineage 8 true' },
    { from: '/familiars?group=colour', want: '7 1 lineage 8 true' },
  ])('groups as $from says', ({ from, want }) => {
    renderView(from);
    expect(slot()).toBe(want);
  });

  it('keeps the grouping in the URL, leaving the other parameters', () => {
    renderView('/familiars?row=some-row');
    fireEvent.click(screen.getByRole('button', { name: 'Origin' }));
    expect(url()).toBe('?row=some-row&group=origin');
    fireEvent.click(screen.getByRole('button', { name: 'State' }));
    expect(url()).toBe('?row=some-row&group=state');
    fireEvent.click(screen.getByRole('button', { name: 'Lineage' }));
    expect(url()).toBe('?row=some-row');
  });

  it('replaces the history entry, so that Back leaves the page', () => {
    renderView();
    fireEvent.click(screen.getByRole('button', { name: 'Origin' }));
    fireEvent.click(screen.getByRole('button', { name: 'Parked 1' }));
    fireEvent.change(searchBox(), { target: { value: 'a' } });
    fireEvent.click(screen.getByRole('button', { name: 'back' }));
    expect(screen.getByText('before')).toBeInTheDocument();
  });

  it('shows one repository, named on a chip that removes the filter', () => {
    renderView('/familiars?repo=repo-kite');
    expect(slot()).toBe('3 0 lineage 8 true');
    expect(pills()[0]).toHaveTextContent('All 3');
    fireEvent.click(screen.getByRole('button', { name: 'Remove repository filter: paper-kite' }));
    expect(url()).toBe('');
    expect(slot()).toBe('7 1 lineage 8 true');
  });

  it('shows the raw id and no rows for an unknown repository', () => {
    renderView('/familiars?repo=nowhere');
    expect(screen.getByRole('button', { name: 'Remove repository filter: nowhere' })).toBeInTheDocument();
    expect(slot()).toBe('0 0 lineage 8 true');
    expect(screen.queryByRole('button', { name: /^Clean up/ })).not.toBeInTheDocument();
  });

  it('cleans up only the filtered repository, and says so', async () => {
    const prune = vi.spyOn(api, 'pruneWorktrees').mockResolvedValue({ worktrees: [], removed: [], skipped: [] });
    renderView('/familiars?repo=repo-kite');
    fireEvent.click(screen.getByRole('button', { name: 'Clean up paper-kite (1)' }));
    fireEvent.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Clean up' }));
    await waitFor(() => expect(state.reload).toHaveBeenCalled());
    expect(prune.mock.calls).toEqual([['repo-kite', { includeParked: false }]]);
  });

  it.each([
    { data: null, want: '0 0 lineage 0 true' },
    { data: { ...FIXTURE_FAMILIARS, available: false, rows: [], unattached: [] }, want: '0 0 lineage 0 false' },
  ])('passes $want to the presenter', ({ data, want }) => {
    renderView('/familiars?state=parked', { ...state, data });
    expect(slot()).toBe(want);
  });
});
