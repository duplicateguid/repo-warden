import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FamiliarStateFilter } from '../skins/ledger/FamiliarStateFilter';
import type { FamiliarListProps, FamiliarStateFilterProps, FamiliarsState } from './useFamiliars';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ search: '', topbar: vi.fn() }));

vi.mock('../shell/ShellContext', () => ({
  useShell: () => ({ searchQuery: mocks.search }),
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

function renderView(url = '/familiars', familiars = state) {
  mocks.search = '';
  return render(
    <MemoryRouter initialEntries={[url]}>
      <FamiliarsView familiars={familiars} />
      <Search />
    </MemoryRouter>,
  );
}

const pills = () => within(screen.getByRole('group', { name: 'Filter by state' })).getAllByRole('button');
const slot = () => screen.getByRole('status').textContent;

describe('FamiliarsView', () => {
  it('counts each state on its pill and publishes the session count', () => {
    renderView();
    expect(pills().map((p) => p.textContent)).toEqual([
      'All 8', 'Needs you 1', 'Active 2', 'Resting 1', 'At risk 1', 'Parked 1', 'Landed 1', 'Orphaned 1',
    ]);
    expect(slot()).toBe('7 1 state 8 true');
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ subtitle: '4 agent sessions' }));
  });

  it.each([
    { url: '/familiars?state=needs-you', pressed: 'Needs you 1', want: '1 0 state 8 true' },
    { url: '/familiars?state=active', pressed: 'Active 2', want: '1 1 state 8 true' },
    { url: '/familiars?state=bogus', pressed: 'All 8', want: '7 1 state 8 true' },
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
    expect(slot()).toBe('7 1 state 8 true');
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
    { name: 'Lineage', want: '7 1 lineage 8 true' },
  ])('groups by $name', ({ name, want }) => {
    renderView();
    fireEvent.click(screen.getByRole('button', { name }));
    expect(slot()).toBe(want);
  });

  it('passes every row on, whatever the filters show', () => {
    renderView('/familiars?state=needs-you');
    expect(screen.getByRole('status')).toHaveAttribute('data-all-rows', '8');
  });

  it('filters by the topbar search', () => {
    const view = renderView();
    mocks.search = 'paper-kite';
    view.rerender(
      <MemoryRouter>
        <FamiliarsView familiars={state} />
      </MemoryRouter>,
    );
    expect(slot()).toBe('3 0 state 8 true');
  });

  it.each([
    { data: null, want: '0 0 state 0 true' },
    { data: { ...FIXTURE_FAMILIARS, available: false, rows: [], unattached: [] }, want: '0 0 state 0 false' },
  ])('passes $want to the presenter', ({ data, want }) => {
    renderView('/familiars?state=parked', { ...state, data });
    expect(slot()).toBe(want);
  });
});
