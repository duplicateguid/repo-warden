import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../../api/client';
import { ENDED, job, REPOS, RUNTIME, sessionJob } from './jobsFixture';
import { ALL_JOBS_LABEL, JobsTray } from './JobsTray';

const mocks = vi.hoisted(() => ({ jobs: vi.fn(), ask: vi.fn() }));
vi.mock('./sessionDock', async (original) => {
  const real = await original<typeof import('./sessionDock')>();
  return { ...real, useShowSession: () => mocks.ask };
});
vi.mock('./jobStore', () => ({ useJobs: () => mocks.jobs() }));

const ago = (ms: number) => new Date(Date.now() - ms).toISOString();
const running = job({ id: 'run', label: 'gol build', state: 'running', startedAt: ago(5000), finishedAt: undefined });
const justDone = job({ id: 'new', label: 'git gc', finishedAt: ago(1000) });
const longDone = job({ id: 'old', label: 'make', finishedAt: ago(3_600_000) });

function Where() {
  const { pathname, search } = useLocation();
  return <span data-testid="where">{pathname + search}</span>;
}

function renderTray(jobs: Job[], linked = true, runtime: typeof RUNTIME | null = RUNTIME, waiting?: ReadonlySet<string>) {
  mocks.jobs.mockReturnValue({ jobs, runtime });
  return render(
    <MemoryRouter>
      <JobsTray repos={REPOS} linked={linked} waiting={waiting} />
      <Where />
    </MemoryRouter>,
  );
}

const button = () => screen.queryByRole('button', { name: /^Jobs/ });
const open = () => fireEvent.keyDown(button()!, { key: 'Enter' });

describe('JobsTray', () => {
  beforeEach(() => vi.clearAllMocks());

  it.each([
    { name: 'there is no runtime', jobs: [running], runtime: { ...RUNTIME, present: false } },
    { name: 'the runtime is not known yet', jobs: [running], runtime: null },
    { name: 'nothing runs or has just ended', jobs: [longDone], runtime: RUNTIME },
    { name: 'there are no jobs', jobs: [], runtime: RUNTIME },
  ])('is not there when $name', ({ jobs, runtime }) => {
    renderTray(jobs, true, runtime);
    expect(button()).toBeNull();
  });

  it.each([
    { jobs: [running, justDone, longDone], want: 'Jobs 1' },
    { jobs: [justDone, longDone], want: 'Jobs 1' },
    { jobs: [running, { ...running, id: 'two' }], want: 'Jobs 2' },
  ])('counts as $want', ({ jobs, want }) => {
    renderTray(jobs);
    expect(button()).toHaveTextContent(want);
  });

  it('lists what runs and what has just ended, and leads to a job', () => {
    renderTray([running, justDone, longDone]);
    open();
    const rows = screen.getAllByRole('menuitem');
    expect(rows.map((row) => row.textContent)).toEqual([
      expect.stringContaining('gol buildcommand · golem · running'),
      expect.stringContaining('git gccommand · golem · done'),
      ALL_JOBS_LABEL,
    ]);
    expect(screen.getByText(/^Last finished: git gc, /)).toBeInTheDocument();
    fireEvent.click(rows[0]);
    expect(screen.getByTestId('where')).toHaveTextContent('/familiars?tab=jobs&job=run');
  });

  it('does not lead anywhere without the Familiars page', () => {
    renderTray([running], false);
    open();
    expect(screen.queryByText(ALL_JOBS_LABEL)).toBeNull();
    fireEvent.click(screen.getByRole('menuitem'));
    expect(screen.getByTestId('where').textContent).toBe('/');
    expect(screen.getByRole('menu')).toBeInTheDocument();
  });

  const endedNow = (change: Partial<Job> = {}) => sessionJob({ ...ENDED, finishedAt: ago(1000), ...change });
  it.each([
    { what: 'a running session', jobs: [sessionJob()], label: 'Open terminal: Claude in golem', action: 'open' },
    { what: 'a session that has just ended', jobs: [endedNow()], label: 'Resume: Claude in golem', action: 'resume' },
  ])('asks for the terminal of $what', ({ jobs, label, action }) => {
    renderTray(jobs);
    open();
    fireEvent.click(screen.getByRole('menuitem', { name: label }));
    expect(mocks.ask).toHaveBeenCalledExactlyOnceWith(action, jobs[0]);
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it.each([
    { what: 'an ended session of Copilot', jobs: [endedNow({ session: { tool: 'copilot', kind: 'work' } })], linked: true },
    { what: 'a command', jobs: [running], linked: true },
    { what: 'a session without the Familiars page', jobs: [sessionJob()], linked: false },
  ])('offers no terminal for $what', ({ jobs, linked }) => {
    renderTray(jobs, linked);
    open();
    expect(screen.queryByRole('menuitem', { name: /^(Open terminal|Resume)/ })).toBeNull();
  });

  it('says which session waits for the user', () => {
    renderTray([sessionJob()], true, RUNTIME, new Set(['s1']));
    open();
    expect(screen.getAllByRole('menuitem')[0]).toHaveTextContent('Claude in golemagent · golem · needs you');
  });

  it('takes a job off once it is no longer new', () => {
    vi.useFakeTimers();
    try {
      renderTray([justDone]);
      expect(button()).not.toBeNull();
      act(() => vi.advanceTimersByTime(5 * 60_000));
      expect(button()).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });
});
