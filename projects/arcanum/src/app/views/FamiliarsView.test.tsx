import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FamiliarsResponse } from '../api/client';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FIXTURE_INSTRUCTIONS } from '../skins/fixtureInstructions';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ topbar: vi.fn(), instructions: vi.fn(), refresh: vi.fn(), jobs: vi.fn() }));

vi.mock('../shell/ShellContext', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shell/ShellContext')>()),
  useTopbar: mocks.topbar,
}));
vi.mock('../components/jobs/jobStore', () => ({ useJobs: () => mocks.jobs() }));
vi.mock('./familiars/JobsTab', () => ({ JobsTab: () => <output>jobs tab</output> }));
vi.mock('./familiars/useInstructions', () => ({ useInstructions: () => mocks.instructions() }));
vi.mock('../components/XTerminal', () => ({ default: ({ socketPath }: { socketPath: string }) => <div data-testid="xterm">{socketPath}</div> }));
vi.mock('../skins/SkinSlot', () => ({ SkinSlot: ({ name }: { name: string }) => <output>{name}</output> }));

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

function renderView(url = '/familiars', data: FamiliarsResponse | null = FIXTURE_FAMILIARS) {
  return render(
    <ShellProvider>
      <MemoryRouter initialEntries={[url]}>
        <FamiliarsView familiars={{ data, toolFound: true, loading: false, error: '', reload: vi.fn() }} />
        <Search />
      </MemoryRouter>
    </ShellProvider>,
  );
}

const tabs = () => screen.getAllByRole('tab').map((tab) => tab.textContent);
const openTab = () => screen.getByRole('tab', { selected: true }).textContent;
const url = () => screen.getByTestId('search').textContent;
const HEADLINE = /of your instructions start every/;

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
    mocks.jobs.mockReturnValue({ jobs: [], runtime: { present: false, running: false }, loaded: true, error: '' });
  });

  const withRuntime = (jobs: unknown[] = []) =>
    mocks.jobs.mockReturnValue({ jobs, runtime: { present: true, running: true }, loaded: true, error: '' });

  it('has a Jobs tab between the others, counting the unfinished jobs, with the runtime', () => {
    withRuntime([{ id: 'a', state: 'running' }, { id: 'b', state: 'done' }]);
    renderView('/familiars?tab=jobs');
    expect(tabs()).toEqual(['Sessions 4', 'Jobs 1', 'Instructions/rules 2']);
    expect(openTab()).toBe('Jobs 1');
    expect(screen.getByText('jobs tab')).toBeInTheDocument();
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ showSearch: false }));
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Sessions 4' }));
    expect(url()).toBe('');
  });

  it('shows Sessions for a link to jobs without the runtime', () => {
    renderView('/familiars?tab=jobs');
    expect(openTab()).toBe('Sessions 4');
  });

  it('waits for the runtime before giving up on a link to jobs', () => {
    mocks.jobs.mockReturnValue({ jobs: [], runtime: null, loaded: false, error: '' });
    renderView('/familiars?tab=jobs');
    expect(screen.queryByText('familiarList')).toBeNull();
    expect(screen.queryByText('jobs tab')).toBeNull();
  });

  it('keeps the Jobs tab open to use when neither tool is set up', () => {
    withRuntime();
    mocks.instructions.mockReturnValue(
      instructionsState({
        ...FIXTURE_INSTRUCTIONS,
        homes: { claude: { found: false, dir: '~/.claude' }, copilot: { found: false, dir: '~/.copilot' } },
      }),
    );
    renderView('/familiars?tab=jobs');
    expect(screen.getByRole('tab', { name: 'Jobs 0' })).toBeEnabled();
    expect(screen.getByRole('tab', { name: 'Sessions –' })).toBeDisabled();
    expect(screen.getByText('jobs tab')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Refresh instruction files' })).toBeNull();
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
    { data: FIXTURE_FAMILIARS, want: ['Sessions 4', 'Instructions/rules 2'] },
    { data: null, want: ['Sessions', 'Instructions/rules 2'] },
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
    expect(openTab()).toBe('Instructions/rules 2');
    expect(screen.getByRole('tabpanel', { name: 'Instructions/rules 2' })).toHaveTextContent(HEADLINE);
    expect(screen.queryByText('familiarList')).toBeNull();
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ showSearch: false }));
  });

  it('writes the tab to the address, keeping the filters of the sessions', () => {
    renderView('/familiars?state=parked&q=kite');
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Instructions/rules 2' }));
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
    await waitFor(() => expect(openTab()).toBe('Instructions/rules 2'));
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
    expect(tabs()).toEqual(['Sessions –', 'Instructions/rules –']);
    for (const tab of screen.getAllByRole('tab')) expect(tab).toBeDisabled();
    expect(screen.queryByText('familiarList')).toBeNull();
    expect(screen.getByText(HEADLINE).closest('p')).toHaveTextContent('– tokens');
    expect(screen.queryByText(/^Checked /)).toBeNull();
    expect(mocks.topbar).toHaveBeenLastCalledWith(expect.objectContaining({ subtitle: undefined, showSearch: false }));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh instruction files' }));
    expect(mocks.refresh).toHaveBeenCalledOnce();
  });

  it('says when the files were read, and reads them again, on the Instructions tab only', () => {
    renderView('/familiars?tab=instructions');
    expect(screen.getByText(/^Checked /)).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh instruction files' }));
    expect(mocks.refresh).toHaveBeenCalledOnce();
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Sessions 4' }));
    expect(screen.queryByRole('button', { name: 'Refresh instruction files' })).toBeNull();
  });

  // deferred: jobs-ux, instructions-ux
  it.skip('opens an agent terminal from the pane, keeps it across tabs and reads the files again when it ends', async () => {
    const [repo] = FIXTURE_INSTRUCTIONS.repos;
    renderView(`/familiars?tab=instructions&sel=${repo.repoId}`);
    fireEvent.click(screen.getByRole('button', { name: 'Work on these with an agent' }));
    expect(await screen.findByTestId('xterm')).toHaveTextContent(`kind=work`);
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Sessions 4' }));
    expect(screen.getByTestId('xterm')).toBeInTheDocument();
    expect(mocks.refresh).not.toHaveBeenCalled();
    fireEvent.mouseDown(screen.getByRole('tab', { name: 'Instructions/rules 2' }));
    fireEvent.click(screen.getAllByRole('button', { name: 'End session' })[0]);
    expect(screen.queryByTestId('xterm')).toBeNull();
    expect(mocks.refresh).toHaveBeenCalledOnce();
  });

  it('blocks a second refresh while one runs', () => {
    mocks.instructions.mockReturnValue({ ...instructionsState(FIXTURE_INSTRUCTIONS), refreshing: true });
    renderView('/familiars?tab=instructions');
    expect(screen.getByRole('button', { name: 'Refresh instruction files' })).toBeDisabled();
  });
});
