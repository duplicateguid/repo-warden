import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../../api/client';
import { DISMISS_FAILED, END_FAILED, JobActions } from './JobActions';
import { ENDED, fixJob, job, sessionJob } from './jobsFixture';

const mocks = vi.hoisted(() => ({ cancel: vi.fn(), remove: vi.fn(), refresh: vi.fn(), ask: vi.fn(), error: vi.fn() }));
vi.mock('../../api/client', () => ({ api: { cancelJob: mocks.cancel, deleteJob: mocks.remove } }));
vi.mock('./jobStore', () => ({ refreshJobs: mocks.refresh }));
vi.mock('./sessionDock', () => ({ askDock: mocks.ask }));
vi.mock('sonner', () => ({ toast: { error: mocks.error } }));

const ended = sessionJob(ENDED);
const show = (one: Job, jobs?: Job[]) => void render(<JobActions job={one} jobs={jobs} />);
const buttons = () => screen.getAllByRole('button').map(({ textContent }) => textContent);
const press = (name: string) => act(async () => void fireEvent.click(screen.getByRole('button', { name })));

describe('JobActions', () => {
  beforeEach(() => {
    for (const mock of Object.values(mocks)) mock.mockReset();
  });

  it.each([
    { what: 'a running session', one: sessionJob(), want: ['Open terminal', 'End'] },
    { what: 'an ended session', one: ended, want: ['Resume', 'Dismiss'] },
    { what: 'an ended session that another job runs', one: ended, jobs: [sessionJob({ id: 'again' }), ended], want: ['Dismiss'] },
    { what: 'an ended session of Copilot', one: sessionJob({ ...ENDED, session: { tool: 'copilot', kind: 'work' } }), want: ['Dismiss'] },
    { what: 'a running fix', one: fixJob(), want: ['Cancel'] },
    { what: 'a queued command', one: job({ state: 'queued' }), want: ['Cancel'] },
    { what: 'an ended command', one: job(), want: ['Dismiss'] },
  ])('offers $want for $what', ({ one, jobs, want }) => {
    show(one, jobs);
    expect(buttons()).toEqual(want);
  });

  it.each([
    { one: sessionJob(), name: 'Open terminal', action: 'open' },
    { one: ended, name: 'Resume', action: 'resume' },
  ])('$name asks the dock to $action', async ({ one, name, action }) => {
    show(one);
    await press(name);
    expect(mocks.ask).toHaveBeenCalledExactlyOnceWith(action, one);
    expect(mocks.cancel).not.toHaveBeenCalled();
  });

  it('lets go of the terminal of a job once it is dismissed', async () => {
    show(ended);
    await press('Dismiss');
    expect(mocks.remove).toHaveBeenCalledExactlyOnceWith('ses');
    expect(mocks.ask).toHaveBeenCalledExactlyOnceWith('forget', ended);
  });

  it.each([
    { one: ended, name: 'Dismiss', call: mocks.remove, message: DISMISS_FAILED },
    { one: sessionJob(), name: 'End', call: mocks.cancel, message: END_FAILED },
  ])('says so when $name fails, and reads the list again', async ({ one, name, call, message }) => {
    call.mockRejectedValue(null);
    show(one);
    await press(name);
    expect(mocks.error).toHaveBeenCalledExactlyOnceWith(message);
    expect(mocks.ask).not.toHaveBeenCalled();
    expect(mocks.refresh).toHaveBeenCalledOnce();
    expect(screen.getByRole('button', { name })).toBeEnabled();
  });

  it('takes one request at a time', async () => {
    mocks.cancel.mockReturnValue(new Promise(() => {}));
    show(fixJob());
    await press('Cancel');
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeDisabled();
    expect(mocks.refresh).not.toHaveBeenCalled();
  });
});
