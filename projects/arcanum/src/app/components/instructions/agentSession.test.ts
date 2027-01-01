import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, JOBS_UNAVAILABLE_CODE, type Job } from '../../api/client';
import { ENDED, job, sessionJob as aSessionJob } from '../jobs/jobsFixture';
import type { JobsSnapshot } from '../jobs/jobStore';
import { agentSocketPath, isOpen, NO_AGENT, useAgentSession } from './agentSession';

const mocks = vi.hoisted(() => ({
  api: { startAgentSession: vi.fn(), resumeAgentSession: vi.fn(), cancelJob: vi.fn() },
  refreshJobs: vi.fn(),
  error: vi.fn(),
}));
vi.mock('../../api/client', async (original) => ({
  ...(await original<typeof import('../../api/client')>()),
  api: mocks.api,
}));
vi.mock('../jobs/jobStore', () => ({ refreshJobs: mocks.refreshJobs }));
vi.mock('sonner', () => ({ toast: { error: mocks.error } }));

const snapshot = (jobs: Job[] = [], fields: Partial<JobsSnapshot> = {}): JobsSnapshot => ({
  jobs,
  runtime: null,
  loaded: true,
  error: '',
  ...fields,
});
const NO_JOBS = snapshot();
const NO_RUNTIME = new ApiError(503, 'pueue is not installed', JOBS_UNAVAILABLE_CODE);

const sessionJob = (change: Partial<Job> = {}) => aSessionJob({ id: 'job-1', repoId: 'kite', ...change });

function show(first: JobsSnapshot = NO_JOBS) {
  const onOver = vi.fn();
  const view = renderHook((jobs: JobsSnapshot) => useAgentSession(onOver, jobs), { initialProps: first });
  return { ...view, onOver, session: () => view.result.current.session };
}
type View = ReturnType<typeof show>;
type Control = View['result']['current'];

/** Does something with the terminal, and lets the answer of the server come. */
const using = ({ result }: View, what: (agent: Control) => void) => act(async () => what(result.current));
const start = (view: View) => using(view, (agent) => agent.start('kite', 'work', 'claude'));

/** An answer of the server that comes when the test says. */
function later<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve: (value: T) => act(async () => resolve(value)), reject: (error: unknown) => act(async () => reject(error)) };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.api.startAgentSession.mockReset().mockResolvedValue({ jobId: 'job-1' });
  mocks.api.resumeAgentSession.mockReset().mockResolvedValue({ jobId: 'job-2' });
  mocks.api.cancelJob.mockReset().mockResolvedValue(sessionJob({ state: 'cancelled' }));
});

describe('starting an agent session', () => {
  it('shows it at once, and attaches to its job when the server has started that', async () => {
    const answer = later<{ jobId: string }>();
    mocks.api.startAgentSession.mockReturnValue(answer.promise);
    const view = show();
    await start(view);
    expect(view.session()).toMatchObject({ key: 1, repoId: 'kite', kind: 'work', tool: 'claude', hidden: false, ended: false, pending: 'start' });
    await answer.resolve({ jobId: 'job-1' });
    expect(view.session()).toMatchObject({ key: 1, jobId: 'job-1', pending: undefined });
    expect(mocks.api.startAgentSession).toHaveBeenCalledExactlyOnceWith('kite', 'work');
    expect(mocks.refreshJobs).toHaveBeenCalledOnce();
  });

  it('opens one terminal at a time', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.start('busy', 'draft', 'claude'));
    expect(view.session()).toMatchObject({ key: 1, repoId: 'kite', kind: 'work' });
    expect(mocks.api.startAgentSession).toHaveBeenCalledOnce();
  });

  it('starts another in place of a finished one', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.finished(1));
    await using(view, (agent) => agent.start('busy', 'draft', 'copilot'));
    expect(view.session()).toMatchObject({ key: 2, repoId: 'busy', tool: 'copilot', ended: false });
  });

  it('takes the terminal away and says why when the server refuses', async () => {
    mocks.api.startAgentSession.mockRejectedValue(new ApiError(409, 'four sessions are open'));
    const view = show();
    await start(view);
    expect(view.session()).toBeNull();
    expect(mocks.error).toHaveBeenCalledExactlyOnceWith('four sessions are open');
    expect(view.onOver).not.toHaveBeenCalled();
  });

  it('ends the job of a session that was ended before there was one', async () => {
    const answer = later<{ jobId: string }>();
    mocks.api.startAgentSession.mockReturnValue(answer.promise);
    const view = show();
    await start(view);
    await using(view, (agent) => agent.end());
    expect(view.session()).toBeNull();
    expect(mocks.api.cancelJob).not.toHaveBeenCalled();
    await answer.resolve({ jobId: 'job-1' });
    expect(mocks.api.cancelJob).toHaveBeenCalledExactlyOnceWith('job-1');
    expect(view.session()).toBeNull();
  });
});

describe('a session in a job', () => {
  it('is ended through its job, and keeps its terminal until that is closed', async () => {
    const answer = later<Job>();
    mocks.api.cancelJob.mockReturnValue(answer.promise);
    const view = show();
    await using(view, (agent) => agent.end());
    expect(view.onOver).not.toHaveBeenCalled();
    await start(view);
    await using(view, (agent) => agent.end());
    await using(view, (agent) => agent.end());
    expect(view.session()).toMatchObject({ pending: 'end', ended: false });
    expect(mocks.api.cancelJob).toHaveBeenCalledExactlyOnceWith('job-1');

    await answer.resolve(sessionJob(ENDED));
    expect(view.session()).toMatchObject({ key: 1, pending: undefined, ended: true });
    expect(view.onOver).toHaveBeenCalledOnce();
    await using(view, (agent) => agent.end());
    expect(view.session()).toBeNull();
    expect(view.onOver).toHaveBeenCalledOnce();
    expect(mocks.api.cancelJob).toHaveBeenCalledOnce();
  });

  it('goes on, and says why, when it cannot be ended', async () => {
    mocks.api.cancelJob.mockRejectedValue(new ApiError(500, 'pueue does not answer'));
    const view = show();
    await start(view);
    await using(view, (agent) => agent.end());
    expect(view.session()).toMatchObject({ jobId: 'job-1', pending: undefined, ended: false });
    expect(mocks.error).toHaveBeenCalledExactlyOnceWith('pueue does not answer');
    expect(mocks.refreshJobs).toHaveBeenCalledTimes(2);
  });

  it('says nothing of a failed end when the agent exited meanwhile', async () => {
    const answer = later<Job>();
    mocks.api.cancelJob.mockReturnValue(answer.promise);
    const view = show();
    await start(view);
    await using(view, (agent) => agent.end());
    await using(view, (agent) => agent.finished(1));
    await answer.reject(new ApiError(409, 'the job has ended'));
    expect(view.session()).toMatchObject({ ended: true });
    expect(mocks.error).not.toHaveBeenCalled();
    expect(view.onOver).toHaveBeenCalledOnce();
  });

  it('keeps a finished terminal, and counts it over only once', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.finished(99));
    expect(view.onOver).not.toHaveBeenCalled();
    await using(view, (agent) => agent.finished(1));
    await using(view, (agent) => agent.finished(1));
    expect(view.session()?.ended).toBe(true);
    await using(view, (agent) => agent.end());
    expect(view.onOver).toHaveBeenCalledOnce();
  });

  it('is over when the list of jobs says so, as after another window ended it', async () => {
    const view = show();
    await start(view);
    view.rerender(snapshot([sessionJob()]));
    expect(view.session()?.ended).toBe(false);
    view.rerender(snapshot([sessionJob(ENDED)]));
    expect(view.session()?.ended).toBe(true);
    view.rerender(snapshot([sessionJob(ENDED)]));
    expect(view.onOver).toHaveBeenCalledOnce();
  });

  it('is attached to again, under a new key, when it is taken back from another window', async () => {
    const view = show();
    await using(view, (agent) => agent.takeBack());
    expect(view.session()).toBeNull();
    await start(view);
    await using(view, (agent) => agent.toggleHidden());
    await using(view, (agent) => agent.takeBack());
    expect(view.session()).toMatchObject({ key: 2, jobId: 'job-1', hidden: false });
    await using(view, (agent) => agent.finished(1));
    expect(view.session()?.ended).toBe(false);
    await using(view, (agent) => agent.finished(2));
    await using(view, (agent) => agent.takeBack());
    expect(view.session()).toMatchObject({ key: 2, ended: true });
  });
});

describe('the sessions that run when the page is opened', () => {
  const older = sessionJob({ id: 'older', repoId: 'busy' });
  const command = job({ state: 'running', finishedAt: undefined });

  it('shows the newest, once the jobs have been read', () => {
    const view = show(snapshot([], { loaded: false }));
    expect(view.session()).toBeNull();
    view.rerender(snapshot([command, sessionJob(), older]));
    expect(view.session()).toMatchObject({ repoId: 'kite', kind: 'work', tool: 'claude', jobId: 'job-1', ended: false });
    expect(mocks.api.startAgentSession).not.toHaveBeenCalled();
  });

  it('looks again after a list that could not be read', () => {
    const view = show(snapshot([], { error: 'down' }));
    view.rerender(snapshot([sessionJob()]));
    expect(view.session()?.jobId).toBe('job-1');
  });

  it.each([
    { what: 'an ended session', jobs: [sessionJob(ENDED)] },
    { what: 'a command', jobs: [command] },
  ])('does not show $what', ({ jobs }) => {
    expect(show(snapshot(jobs)).session()).toBeNull();
  });

  it('does not take one that starts later from the window it was started in', () => {
    const view = show();
    view.rerender(snapshot([sessionJob()]));
    expect(view.session()).toBeNull();
  });

  it('leaves the one that was started here meanwhile', async () => {
    const view = show(snapshot([], { loaded: false }));
    await start(view);
    view.rerender(snapshot([sessionJob(), older]));
    expect(view.session()).toMatchObject({ key: 1, jobId: 'job-1' });
  });
});

describe('opening the session of a job', () => {
  it('shows it in place of the one shown, which runs on', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.open(sessionJob({ id: 'other', repoId: undefined, session: { tool: 'copilot', kind: 'draft' } })));
    expect(view.session()).toMatchObject({ key: 2, jobId: 'other', repoId: '', tool: 'copilot', kind: 'draft', ended: false });
    expect(mocks.api.cancelJob).not.toHaveBeenCalled();
    expect(view.onOver).not.toHaveBeenCalled();
  });

  it('unfolds the ended one that is shown, and keeps what it printed', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.finished(1));
    await using(view, (agent) => agent.toggleHidden());
    await using(view, (agent) => agent.open(sessionJob(ENDED)));
    expect(view.session()).toMatchObject({ key: 1, hidden: false, ended: true });
  });

  it('does nothing for a job without a session, or while the server is asked for something', async () => {
    const view = show();
    await using(view, (agent) => agent.open(job()));
    expect(view.session()).toBeNull();
    mocks.api.startAgentSession.mockReturnValue(new Promise(() => {}));
    await start(view);
    await using(view, (agent) => agent.open(sessionJob({ id: 'other' })));
    expect(view.session()).toMatchObject({ key: 1, pending: 'start' });
  });
});

describe('resuming an ended session', () => {
  async function ended(change: Partial<Job> = {}) {
    const view = show();
    await using(view, (agent) => agent.open(sessionJob({ ...ENDED, ...change })));
    return view;
  }

  it('goes on in a new job', async () => {
    const answer = later<{ jobId: string }>();
    mocks.api.resumeAgentSession.mockReturnValue(answer.promise);
    const view = await ended();
    await using(view, (agent) => agent.resume());
    await using(view, (agent) => agent.resume());
    await using(view, (agent) => agent.end());
    await using(view, (agent) => agent.start('busy', 'draft', 'claude'));
    expect(view.session()).toMatchObject({ key: 1, ended: true, pending: 'resume' });
    await answer.resolve({ jobId: 'job-2' });
    expect(view.session()).toMatchObject({ key: 2, jobId: 'job-2', repoId: 'kite', ended: false, pending: undefined });
    expect(mocks.api.resumeAgentSession).toHaveBeenCalledExactlyOnceWith('job-1');
    expect(mocks.api.startAgentSession).not.toHaveBeenCalled();
    expect(mocks.refreshJobs).toHaveBeenCalledOnce();
  });

  it('stays ended, and says why, when the server refuses', async () => {
    mocks.api.resumeAgentSession.mockRejectedValue(new ApiError(409, 'another session runs there'));
    const view = await ended();
    await using(view, (agent) => agent.resume());
    expect(view.session()).toMatchObject({ key: 1, ended: true, pending: undefined });
    expect(mocks.error).toHaveBeenCalledExactlyOnceWith('another session runs there');
  });

  it.each([
    { what: 'one of Copilot', change: { session: { tool: 'copilot', kind: 'work' } } },
    { what: 'one that runs', change: { state: 'running' } },
  ] as const)('is not for $what', async ({ change }) => {
    const view = await ended(change);
    await using(view, (agent) => agent.resume());
    expect(mocks.api.resumeAgentSession).not.toHaveBeenCalled();
  });

  it('is not for no session', async () => {
    const view = show();
    await using(view, (agent) => agent.resume());
    expect(mocks.api.resumeAgentSession).not.toHaveBeenCalled();
  });
});

describe('a session where jobs cannot be run', () => {
  beforeEach(() => {
    mocks.api.startAgentSession.mockRejectedValue(NO_RUNTIME);
  });

  it('is its socket, and is over and gone at once when it is ended', async () => {
    const view = show();
    await start(view);
    expect(view.session()).toMatchObject({ key: 1, jobId: undefined, pending: undefined, ended: false });
    expect(mocks.error).not.toHaveBeenCalled();
    await using(view, (agent) => agent.end());
    await using(view, (agent) => agent.end());
    expect(view.session()).toBeNull();
    expect(view.onOver).toHaveBeenCalledOnce();
    expect(mocks.api.cancelJob).not.toHaveBeenCalled();
  });

  it('cannot be resumed or taken back', async () => {
    const view = show();
    await start(view);
    await using(view, (agent) => agent.takeBack());
    expect(view.session()?.key).toBe(1);
    await using(view, (agent) => agent.finished(1));
    await using(view, (agent) => agent.resume());
    expect(mocks.api.resumeAgentSession).not.toHaveBeenCalled();
    expect(mocks.refreshJobs).not.toHaveBeenCalled();
  });
});

it('folds and unfolds the terminal, if there is one', async () => {
  const view = show();
  await using(view, (agent) => agent.toggleHidden());
  expect(view.session()).toBeNull();
  await start(view);
  await using(view, (agent) => agent.toggleHidden());
  expect(view.session()?.hidden).toBe(true);
  await using(view, (agent) => agent.toggleHidden());
  expect(view.session()?.hidden).toBe(false);
});

describe('agent session helpers', () => {
  it.each([
    { session: { repoId: 'a&b', kind: 'shared_source' }, want: '/ws/terminal/agent?repoId=a%26b&kind=shared_source' },
    { session: { repoId: 'a&b', kind: 'work', jobId: 'j&1' }, want: '/ws/terminal/agent?job=j%261' },
  ] as const)('asks for $want', ({ session, want }) => {
    expect(agentSocketPath(session)).toBe(want);
  });

  it('has no terminal to offer by default', () => {
    NO_AGENT.start('kite', 'work', 'claude');
    NO_AGENT.end();
    NO_AGENT.finished(1);
    NO_AGENT.toggleHidden();
    expect(isOpen(NO_AGENT.session)).toBe(false);
  });
});
