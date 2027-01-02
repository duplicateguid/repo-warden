/**
 * The agent terminal of the Familiars page with the page's own parts: the store
 * of jobs, the tabs and the dock. Only the server and the terminal are stand-ins.
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, JOBS_UNAVAILABLE_CODE, type Job } from '../api/client';
import { ENDED, RUNTIME, sessionJob } from '../components/jobs/jobsFixture';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { FIXTURE_INSTRUCTIONS } from '../skins/fixtureInstructions';
import { FamiliarsView } from './FamiliarsView';

const mocks = vi.hoisted(() => ({ refresh: vi.fn(), mounts: 0, end: undefined as (() => void) | undefined }));
vi.mock('./familiars/useInstructions', () => ({
  useInstructions: () => ({ data: FIXTURE_INSTRUCTIONS, loading: false, error: '', refreshing: false, reload: vi.fn(), refresh: mocks.refresh }),
}));
vi.mock('../hooks/useLiveRefresh', () => ({ useLiveRefresh: vi.fn() }));
vi.mock('../components/instructions/SetupStrip', () => ({ SetupStrip: () => null }));
vi.mock('../skins/SkinSlot', () => ({ SkinSlot: () => null }));
vi.mock('../components/XTerminal', async () => {
  const { useEffect } = await import('react');
  return {
    default: ({ socketPath, onEnd }: { socketPath: string; onEnd: () => void }) => {
      mocks.end = onEnd;
      useEffect(() => {
        mocks.mounts += 1;
      }, []);
      return <div data-testid="xterm">{socketPath}</div>;
    },
  };
});

const [repo] = FIXTURE_INSTRUCTIONS.repos;
const REPOS = [{ id: repo.repoId, name: 'paper-kite' }];
const INSTRUCTIONS = `/familiars?tab=instructions&sel=${repo.repoId}`;
const START = 'Draft instructions';
const inRepo = (change: Partial<Job> = {}) => sessionJob({ repoId: repo.repoId, label: 'Claude in paper-kite', ...change });

/** The jobs as the server has them. */
let jobs: Job[] = [];
const startJob = (one: Job) => {
  jobs = [one, ...jobs];
  return Promise.resolve({ jobId: one.id });
};

const open = (url: string) =>
  act(async () => {
    render(
      <ShellProvider>
        <MemoryRouter initialEntries={[url]}>
          <FamiliarsView familiars={{ data: FIXTURE_FAMILIARS, toolFound: true, loading: false, error: '', reload: vi.fn() }} repos={REPOS} />
        </MemoryRouter>
      </ShellProvider>,
    );
  });
/** Takes the page away, as a reload does, and opens it again. */
const reload = async (url: string) => {
  cleanup();
  await open(url);
};

const dock = () => screen.queryByRole('region', { name: 'Agent terminal' });
const inDock = () => within(dock()!);
const press = (button: HTMLElement) => act(async () => void fireEvent.click(button));
const tab = (name: RegExp) => act(async () => void fireEvent.mouseDown(screen.getByRole('tab', { name })));
const path = () => screen.getByTestId('xterm').textContent;

beforeEach(() => {
  vi.restoreAllMocks();
  mocks.refresh.mockReset();
  mocks.mounts = 0;
  jobs = [];
  vi.spyOn(api, 'listJobs').mockImplementation(() => Promise.resolve({ jobs }));
  vi.spyOn(api, 'getJobRuntime').mockResolvedValue(RUNTIME);
  vi.spyOn(api, 'getInstructionPass').mockResolvedValue({});
  vi.spyOn(api, 'listInstructionProposals').mockResolvedValue({ proposals: [], undoLost: [], dropped: [], agentRepoIds: [] });
  vi.spyOn(api, 'startAgentSession').mockImplementation(() => startJob(inRepo()));
  vi.spyOn(api, 'resumeAgentSession').mockImplementation(() => startJob(inRepo({ id: 'again' })));
  vi.spyOn(api, 'cancelJob').mockImplementation((id) => {
    jobs = jobs.map((one) => (one.id === id ? { ...one, ...ENDED, state: 'cancelled' } : one));
    return Promise.resolve(jobs[0]);
  });
  vi.spyOn(api, 'deleteJob').mockImplementation((id) => {
    jobs = jobs.filter((one) => one.id !== id);
    return Promise.resolve();
  });
});

describe('the agent terminal of the Familiars page', () => {
  it('opens from the pane, stays the same across tabs, and the files are read again when it ends', async () => {
    await open(INSTRUCTIONS);
    await press(screen.getByRole('button', { name: START }));
    expect(api.startAgentSession).toHaveBeenCalledExactlyOnceWith(repo.repoId, 'draft');
    expect(await screen.findByTestId('xterm')).toHaveTextContent('/ws/terminal/agent?job=ses');
    for (const name of [/^Sessions/, /^Jobs/, /^Instructions/]) {
      await tab(name);
      expect(path()).toContain('job=ses');
    }
    expect(mocks.mounts).toBe(1);
    expect(mocks.refresh).not.toHaveBeenCalled();

    await press(inDock().getByRole('button', { name: 'End session' }));
    expect(api.cancelJob).toHaveBeenCalledExactlyOnceWith('ses');
    expect(mocks.refresh).toHaveBeenCalledOnce();
    expect(screen.getByTestId('xterm')).toBeInTheDocument();
    await press(inDock().getByRole('button', { name: 'Close' }));
    expect(dock()).toBeNull();
    expect(mocks.refresh).toHaveBeenCalledOnce();
  });

  it('is there again after a reload, on any tab, and no second agent is started', async () => {
    await open(INSTRUCTIONS);
    await press(screen.getByRole('button', { name: START }));
    for (const url of [INSTRUCTIONS, '/familiars', '/familiars?tab=jobs']) {
      await reload(url);
      expect(await screen.findByTestId('xterm')).toHaveTextContent('/ws/terminal/agent?job=ses');
      expect(inDock().getByRole('heading')).toHaveTextContent('Claude in paper-kite');
    }
    expect(api.startAgentSession).toHaveBeenCalledOnce();
    expect(api.cancelJob).not.toHaveBeenCalled();
  });

  it('is not there after a reload once the session has ended', async () => {
    jobs = [inRepo(ENDED)];
    await open('/familiars');
    expect(dock()).toBeNull();
  });

  it('is resumed from its header, in a new job', async () => {
    jobs = [inRepo()];
    await open('/familiars');
    await screen.findByTestId('xterm');
    await act(async () => mocks.end?.());
    await press(inDock().getByRole('button', { name: 'Resume' }));
    expect(api.resumeAgentSession).toHaveBeenCalledExactlyOnceWith('ses');
    expect(path()).toContain('job=again');
    expect(inDock().getByRole('button', { name: 'End session' })).toBeInTheDocument();
  });

  it('is resumed from the Jobs tab, and goes when its job is dismissed', async () => {
    jobs = [inRepo(ENDED)];
    await open('/familiars?tab=jobs');
    const details = () => within(screen.getByRole('complementary', { name: 'Job details' }));
    await press(details().getByRole('button', { name: 'Resume' }));
    expect(await screen.findByTestId('xterm')).toHaveTextContent('job=again');

    await press(details().getByRole('button', { name: 'End' }));
    expect(inDock().getByRole('status')).toHaveTextContent('the session has ended');
    await press(details().getByRole('button', { name: 'Dismiss' }));
    expect(api.deleteJob).toHaveBeenCalledExactlyOnceWith('again');
    expect(dock()).toBeNull();
  });

  it('shows the session that is opened from the Jobs tab in place of the one shown', async () => {
    jobs = [inRepo(), sessionJob({ id: 'other', repoId: undefined, session: { tool: 'copilot', kind: 'draft' } })];
    await open('/familiars?tab=jobs&job=other');
    expect(await screen.findByTestId('xterm')).toHaveTextContent('job=ses');
    await press(within(screen.getByRole('complementary', { name: 'Job details' })).getByRole('button', { name: 'Open terminal' }));
    expect(path()).toContain('job=other');
    expect(api.cancelJob).not.toHaveBeenCalled();
  });

  it('ends with the page where jobs cannot be run', async () => {
    vi.mocked(api.getJobRuntime).mockResolvedValue({ present: false, running: false });
    vi.mocked(api.startAgentSession).mockRejectedValue(new ApiError(503, 'no pueue', JOBS_UNAVAILABLE_CODE));
    await open(INSTRUCTIONS);
    await press(screen.getByRole('button', { name: START }));
    expect(await screen.findByTestId('xterm')).toHaveTextContent(`/ws/terminal/agent?repoId=${repo.repoId}&kind=draft`);
    await press(inDock().getByRole('button', { name: 'End session' }));
    expect(dock()).toBeNull();
    expect(mocks.refresh).toHaveBeenCalledOnce();
  });
});
