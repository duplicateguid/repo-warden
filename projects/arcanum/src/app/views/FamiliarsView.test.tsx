import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FamiliarsResponse } from '../api/client';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FIXTURE_INSTRUCTIONS } from '../skins/fixtureInstructions';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ topbar: vi.fn(), instructions: vi.fn(), refresh: vi.fn() }));

vi.mock('../shell/ShellContext', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shell/ShellContext')>()),
  useTopbar: mocks.topbar,
}));
vi.mock('./familiars/useInstructions', () => ({ useInstructions: () => mocks.instructions() }));
vi.mock('../skins/SkinSlot', () => ({ SkinSlot: ({ name }: { name: string }) => <output>{name}</output> }));

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

function renderView(url = '/familiars', data: FamiliarsResponse | null = FIXTURE_FAMILIARS) {
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={[url]}>
        <FamiliarsView familiars={{ data, available: true, loading: false, error: '', reload: vi.fn() }} />
        <Search />
      </MemoryRouter>
    </ShellProvider>,
  );
}

const tabs = () => screen.getAllByRole('tab').map((tab) => tab.textContent);
const openTab = () => screen.getByRole('tab', { selected: true }).textContent;
const url = () => screen.getByTestId('search').textContent;
const HEADLINE = /tokens of your instructions start every/;

const instructionsState = (data: typeof FIXTURE_INSTRUCTIONS | null) => ({
  data,
  loading: data === null,
  error: '',
  refreshing: false,
  reload: vi.fn(),
  refresh: mocks.refresh,
});

describe('FamiliarsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.instructions.mockReturnValue(instructionsState(FIXTURE_INSTRUCTIONS));
  });

  it.each([
    { on: 'the fixture', data: FIXTURE_FAMILIARS, subtitle: '4 agent sessions' },
    { on: 'one session', data: { ...FIXTURE_FAMILIARS, rows: FIXTURE_FAMILIARS.rows.slice(0, 1), unattached: [] }, subtitle: '1 agent session' },
    { on: 'nothing loaded', data: null, subtitle: undefined },
  ])('publishes the session count and the search box, on $on', ({ data, subtitle }) => {
    renderView('/familiars', data);
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ subtitle, showSearch: true }));
    expect(screen.getByText('familiarList')).toBeInTheDocument();
  });

  it.each([
    { data: FIXTURE_FAMILIARS, want: ['Sessions 4', 'Instructions/rules 3'] },
    { data: null, want: ['Sessions', 'Instructions/rules 3'] },
  ])('labels its tabs $want', ({ data, want }) => {
    renderView('/familiars', data);
    expect(tabs()).toEqual(want);
  });

  it.each(['/familiars', '/familiars?tab=sessions', '/familiars?tab=runes', '/familiars?state=parked'])('opens Sessions from %s', (from) => {
    renderView(from);
    expect(openTab()).toBe('Sessions 4');
    expect(screen.queryByText(HEADLINE)).toBeNull();
  });

  it('opens Instructions from its link, without the search box', () => {
    renderView('/familiars?tab=instructions');
    expect(openTab()).toBe('Instructions/rules 3');
    expect(screen.getByRole('tabpanel', { name: 'Instructions/rules 3' })).toHaveTextContent(HEADLINE);
    expect(screen.queryByText('familiarList')).toBeNull();
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ showSearch: false }));
  });

  it('writes the tab to the address, keeping the filters of the sessions', () => {
    renderView('/familiars?state=parked&q=kite');
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Instructions/rules 3' }));
    expect(url()).toBe('?state=parked&q=kite&tab=instructions');
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Sessions 4' }));
    expect(url()).toBe('?state=parked&q=kite');
    expect(screen.getByText('familiarList')).toBeInTheDocument();
  });

  it('moves between the tabs with the arrow keys', async () => {
    renderView();
    const sessions = screen.getByRole('tab', { name: 'Sessions 4' });
    sessions.focus();
    fireEvent.keyDown(sessions, { key: 'ArrowRight' });
    await waitFor(() => expect(openTab()).toBe('Instructions/rules 3'));
    expect(document.activeElement).toHaveTextContent('Instructions/rules');
    fireEvent.keyDown(document.activeElement!, { key: 'ArrowLeft' });
    await waitFor(() => expect(openTab()).toBe('Sessions 4'));
    expect(url()).toBe('');
  });

  it.each(['/familiars', '/familiars?tab=instructions'])('greys %s when neither tool is set up', (from) => {
    mocks.instructions.mockReturnValue(
      instructionsState({
        ...FIXTURE_INSTRUCTIONS,
        homes: { claude: { found: false, dir: '~/.claude' }, copilot: { found: false, dir: '~/.copilot' } },
      }),
    );
    renderView(from);
    expect(screen.getByRole('tabpanel')).toHaveTextContent('Arcanum looked for ~/.claude and ~/.copilot');
    expect(tabs()).toEqual(['Sessions', 'Instructions/rules']);
    expect(screen.queryByText('familiarList')).toBeNull();
    expect(screen.queryByText(HEADLINE)).toBeNull();
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ showSearch: false }));
    fireEvent.click(screen.getByRole('button', { name: 'Look again' }));
    expect(mocks.refresh).toHaveBeenCalledOnce();
  });
});
