/** The page with its real table and pane: selection, keys and the width of the page. */
import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { FamiliarsResponse } from '../../api/client';
import { DETAILS_LABEL } from '../../components/familiar/FamiliarDetails';
import { coordinator, firstAgent, LINEAGE_ROWS } from '../../components/familiar/lineageFixture';
import { ShellProvider } from '../../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import type { FamiliarsState } from '../useFamiliars';
import { SessionsTab, WIDE_PAGE_PX } from './SessionsTab';

const state = (data: FamiliarsResponse | null = FIXTURE_FAMILIARS): FamiliarsState => ({
  data,
  toolFound: true,
  loading: false,
  error: '',
  reload: vi.fn(),
});

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

const page = (familiars: FamiliarsState, url: string) => (
  <ShellProvider>
    <MemoryRouter initialEntries={[url]}>
      <SessionsTab familiars={familiars} />
      <Search />
    </MemoryRouter>
  </ShellProvider>
);

async function show(url = '/familiars', familiars = state()) {
  const view = render(page(familiars, url));
  await screen.findByRole('table');
  return view;
}

const pane = () => screen.getByRole('complementary', { name: DETAILS_LABEL });
const title = () => within(pane()).getByRole('heading', { level: 2 }).textContent;
const selectedRow = () => screen.getByRole('row', { selected: true });
const url = () => screen.getByTestId('search').textContent;
const headers = () => screen.getAllByRole('columnheader').map((cell) => cell.textContent);

describe('SessionsTab with its details', () => {
  afterEach(() => vi.restoreAllMocks());

  it('selects the most urgent row on load and shows it', async () => {
    await show();
    expect(title()).toBe('Choose a default theme');
    expect(selectedRow()).toHaveTextContent('Choose a default theme');
    expect(url()).toBe('');
  });

  it('shows the row the address names, and writes the one clicked', async () => {
    const parked = FIXTURE_FAMILIARS.rows[4];
    await show(`/familiars?row=${encodeURIComponent(parked.id)}`);
    expect(title()).toBe('fix/retries');
    fireEvent.click(screen.getByRole('row', { name: /Add export endpoint/ }));
    expect(title()).toBe('Add export endpoint');
    expect(new URLSearchParams(url()!).get('row')).toBe(FIXTURE_FAMILIARS.rows[1].id);
  });

  it('moves the selection with the arrow keys', async () => {
    await show();
    fireEvent.keyDown(selectedRow(), { key: 'ArrowDown' });
    expect(title()).toBe('Add export endpoint');
    expect(document.activeElement).toBe(selectedRow());
    expect(new URLSearchParams(url()!).get('row')).toBe(FIXTURE_FAMILIARS.rows[1].id);
  });

  it('selects the most urgent row that a filter leaves', async () => {
    await show('/familiars?state=parked');
    expect(title()).toBe('fix/retries');
  });

  it('has no pane while there is nothing to select', async () => {
    render(page(state(), '/familiars?q=no-such-row'));
    expect(await screen.findByText('Nothing matches the filters')).toBeInTheDocument();
    expect(screen.queryByRole('complementary')).toBeNull();
  });

  it.each([
    { on: 'an 1100px window', width: 958, why: false, size: 'w-[340px]' },
    { on: 'an 1100px window at Extra Wide', width: 1032, why: false, size: 'w-[340px]' },
    { on: 'a page just under the threshold', width: WIDE_PAGE_PX - 1, why: false, size: 'w-[340px]' },
    { on: 'a page at the threshold', width: WIDE_PAGE_PX, why: true, size: 'w-[380px]' },
    { on: 'a 1440px window', width: 1222, why: true, size: 'w-[380px]' },
  ])('has a $size pane, and Why is $why, on $on', async ({ width, why, size }) => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width);
    await show();
    expect(headers().includes('Why')).toBe(why);
    expect(pane()).toHaveClass(size, 'sticky');
  });

  // jsdom lays nothing out: these are the classes that place the pane.
  it('has its pane beside the table, and below it in a narrow window', async () => {
    await show();
    expect(pane()).toHaveClass('max-[900px]:w-full', 'max-[900px]:top-auto', 'max-[900px]:-bottom-3');
    expect(pane().parentElement).toHaveClass('flex', 'max-[900px]:flex-col');
    expect(pane().previousElementSibling).toContainElement(screen.getByRole('table'));
  });

  it('goes from a row to the session that started it', async () => {
    const data = { ...FIXTURE_FAMILIARS, rows: LINEAGE_ROWS, unattached: [] };
    await show(`/familiars?group=lineage&row=${encodeURIComponent(coordinator.id)}`, state(data));
    expect(title()).toBe('Coordinate');
    fireEvent.click(within(pane()).getByRole('button', { name: 'Plan the work' }));
    expect(title()).toBe('Plan the work');
  });

  it('selects the parent that a collapse closes over the selection', async () => {
    const data = { ...FIXTURE_FAMILIARS, rows: LINEAGE_ROWS, unattached: [] };
    await show(`/familiars?group=lineage&row=${encodeURIComponent(firstAgent.id)}`, state(data));
    fireEvent.click(screen.getByRole('button', { name: 'Collapse Coordinate' }));
    expect(title()).toBe('Coordinate');
    expect(selectedRow()).toHaveTextContent('Coordinate');
  });

  it('selects the most urgent row again when the selected one disappears', async () => {
    const view = await show();
    fireEvent.click(screen.getByRole('row', { name: /fix\/retries/ }));
    const rows = FIXTURE_FAMILIARS.rows.filter((row) => row.id !== FIXTURE_FAMILIARS.rows[4].id);
    view.rerender(page(state({ ...FIXTURE_FAMILIARS, rows }), '/familiars'));
    expect(screen.getAllByRole('row', { selected: true })).toHaveLength(1);
    expect(title()).toBe('Choose a default theme');
  });
});
