import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../../api/client';
import { job, REPOS, RUNTIME } from './jobsFixture';
import { ALL_JOBS_LABEL, JobsTray } from './JobsTray';

const mocks = vi.hoisted(() => ({ jobs: vi.fn() }));
vi.mock('./jobStore', () => ({ useJobs: () => mocks.jobs() }));

const ago = (ms: number) => new Date(Date.now() - ms).toISOString();
const running = job({ id: 'run', label: 'gol build', state: 'running', startedAt: ago(5000), finishedAt: undefined });
const justDone = job({ id: 'new', label: 'git gc', finishedAt: ago(1000) });
const longDone = job({ id: 'old', label: 'make', finishedAt: ago(3_600_000) });

function Where() {
  const { pathname, search } = useLocation();
  return <span data-testid="where">{pathname + search}</span>;
}

function renderTray(jobs: Job[], linked = true, runtime: typeof RUNTIME | null = RUNTIME) {
  mocks.jobs.mockReturnValue({ jobs, runtime });
  return render(
    <MemoryRouter>
      <JobsTray repos={REPOS} linked={linked} />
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
});
