import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job, JobRuntime } from '../../api/client';
import { ENDED, fixJob, job, REPOS, RUNTIME, sessionJob } from '../../components/jobs/jobsFixture';
import { COPIED_TEXT, COPY_FAILED_TEXT, NO_OUTPUT_TEXT, WAITING_TEXT } from '../../components/jobs/JobOutputPanel';
import { CANCEL_FAILED, DISMISS_FAILED } from '../../components/jobs/JobActions';
import { EMPTY_TEXT, JobsTab, RETENTION_TEXT, runtimeText } from './JobsTab';

const mocks = vi.hoisted(() => ({
  jobs: vi.fn(),
  refresh: vi.fn(),
  refreshRuntime: vi.fn(),
  cancel: vi.fn(),
  remove: vi.fn(),
  output: vi.fn(),
  retry: vi.fn(),
  toast: { success: vi.fn(), error: vi.fn() },
}));
vi.mock('../../components/jobs/jobStore', () => ({
  useJobs: () => mocks.jobs(),
  refreshJobs: mocks.refresh,
  refreshJobRuntime: mocks.refreshRuntime,
}));
vi.mock('../../components/jobs/useJobOutput', () => ({ MAX_OUTPUT_LINES: 5000, useJobOutput: () => mocks.output() }));
vi.mock('../../api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/client')>()),
  api: { cancelJob: mocks.cancel, deleteJob: mocks.remove },
}));
vi.mock('sonner', () => ({ toast: mocks.toast }));
vi.mock('../../skins/SkinSlot', () => ({
  SkinSlot: ({ onSelect, selected }: { onSelect: (next: string) => void; selected: string }) => (
    <button type="button" onClick={() => onSelect('failed')}>filter {selected}</button>
  ),
}));

const running = job({ id: 'run', label: 'gol build', state: 'running', finishedAt: undefined });
const done = job({ id: 'done', label: 'git gc' });
const failed = job({ id: 'bad', label: 'helm lint', state: 'failed', exitCode: 2, repoId: undefined });
const OUTPUT = { lines: [{ line: '\u001b[32mok\u001b[0m <b>', offset: 10 }], truncated: false, ended: false, error: '', retry: mocks.retry };

function Search() {
  return <span data-testid="search">{useLocation().search}</span>;
}

function renderTab(url = '/familiars?tab=jobs', jobs: Job[] = [running, done, failed], extra: { loaded?: boolean; error?: string; runtime?: JobRuntime | null; waiting?: ReadonlySet<string> } = {}) {
  const { waiting } = extra;
  mocks.jobs.mockReturnValue({ jobs, runtime: RUNTIME, loaded: true, error: '', ...extra });
  return render(
    <MemoryRouter initialEntries={[url]}>
      <JobsTab repos={REPOS} waiting={waiting} />
      <Search />
    </MemoryRouter>,
  );
}

const details = () => within(screen.getByRole('complementary', { name: 'Job details' }));
const url = () => screen.getByTestId('search').textContent;
const rowsOf = (name: string) => within(screen.getByRole('table', { name })).getAllByRole('row').slice(1);

describe('JobsTab', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.output.mockReturnValue(OUTPUT);
    mocks.cancel.mockResolvedValue({});
    mocks.remove.mockResolvedValue(undefined);
  });

  it('says that it is reading until the jobs are there', () => {
    renderTab(undefined, [], { loaded: false });
    expect(screen.getByText('Reading jobs…')).toBeInTheDocument();
  });

  it('shows the two tables, the slots and the first running job', () => {
    renderTab();
    expect(rowsOf('Running')).toHaveLength(1);
    expect(rowsOf('Recent')).toHaveLength(2);
    expect(screen.getByText('Commands: 1 of 10 slots')).toBeInTheDocument();
    expect(screen.getByText('Runtime: pueue 4.0.5, ready')).toBeInTheDocument();
    expect(details().getByRole('heading', { level: 2 })).toHaveTextContent('gol build');
    expect(mocks.refreshRuntime).toHaveBeenCalled();
  });

  it('keeps the selected job and the filter in the address', () => {
    renderTab();
    fireEvent.click(screen.getByRole('button', { name: 'helm lint' }));
    expect(url()).toBe('?tab=jobs&job=bad');
    expect(details().getByRole('status')).toHaveTextContent('failed · exit 2');
    fireEvent.click(screen.getByRole('button', { name: 'filter all' }));
    expect(url()).toBe('?tab=jobs&job=bad&show=failed');
    expect(screen.getByText('Nothing is running.')).toBeInTheDocument();
    expect(rowsOf('Recent')).toHaveLength(1);
  });

  it.each([
    { from: '/familiars?tab=jobs&job=done', want: 'git gc' },
    { from: '/familiars?tab=jobs&job=unknown', want: 'gol build' },
  ])('opens $from on $want', ({ from, want }) => {
    renderTab(from);
    expect(details().getByRole('heading', { level: 2 })).toHaveTextContent(want);
  });

  it('says what shows up there while there is no job, without tables or details', () => {
    renderTab(undefined, []);
    expect(screen.getByRole('heading', { name: EMPTY_TEXT })).toBeInTheDocument();
    expect(screen.getAllByRole('listitem').map((item) => item.textContent)).toEqual([
      expect.stringMatching(/^Agent sessions /),
      expect.stringMatching(/^Fixes of CVEs /),
      expect.stringMatching(/^Commands /),
      expect.stringMatching(/^Cantrips /),
    ]);
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(screen.queryByText('No finished jobs.')).toBeNull();
    expect(screen.getByText(RETENTION_TEXT)).toBeInTheDocument();
  });

  it('keeps the tables when the filter leaves nothing, or the list could not be read', () => {
    renderTab('/familiars?tab=jobs&show=failed', [done]);
    expect(screen.getByText('Nothing is running.')).toBeInTheDocument();
    expect(screen.getByText('No finished jobs.')).toBeInTheDocument();
    expect(screen.queryByText(EMPTY_TEXT)).toBeNull();
    expect(screen.queryByRole('complementary')).toBeNull();
  });

  it('offers to read the list again after a failure', () => {
    renderTab(undefined, [], { error: 'down' });
    expect(screen.getByRole('alert')).toHaveTextContent('down');
    expect(screen.queryByText(EMPTY_TEXT)).toBeNull();
    expect(screen.getByText('No finished jobs.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(mocks.refresh).toHaveBeenCalled();
  });

  it('lists the steps of a job that has them', () => {
    renderTab(undefined, [job({ state: 'running', finishedAt: undefined, startedAt: undefined, steps: [{ name: 'push', state: 'running' }] })]);
    expect(details().getByRole('list', { name: 'Steps' })).toHaveTextContent('push');
    expect(details().getByText(/not started/)).toBeInTheDocument();
  });

  it.each([
    { from: 'run', label: 'Cancel', call: () => mocks.cancel, message: CANCEL_FAILED },
    { from: 'done', label: 'Dismiss', call: () => mocks.remove, message: DISMISS_FAILED },
  ])('$label acts on the job, then reads the list', async ({ from, label, call, message }) => {
    renderTab(`/familiars?tab=jobs&job=${from}`);
    fireEvent.click(details().getByRole('button', { name: label }));
    await waitFor(() => expect(mocks.refresh).toHaveBeenCalledOnce());
    expect(call()).toHaveBeenCalledWith(from);
    expect(mocks.toast.error).not.toHaveBeenCalled();

    call().mockRejectedValueOnce(null);
    await waitFor(() => expect(details().getByRole('button', { name: label })).toBeEnabled());
    fireEvent.click(details().getByRole('button', { name: label }));
    await waitFor(() => expect(mocks.toast.error).toHaveBeenCalledWith(message));
  });

  it('shows the output with its colours, escaped, and copies it without them', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { ...navigator, clipboard: { writeText } });
    renderTab();
    const log = details().getByLabelText('Output');
    expect(log.textContent).toBe('ok <b>');
    expect(log.querySelector('b')).toBeNull();
    fireEvent.scroll(log);
    fireEvent.click(details().getByRole('button', { name: 'Copy' }));
    await waitFor(() => expect(mocks.toast.success).toHaveBeenCalledWith(COPIED_TEXT));
    expect(writeText).toHaveBeenCalledWith('ok <b>');
    writeText.mockRejectedValueOnce(new Error('denied'));
    fireEvent.click(details().getByRole('button', { name: 'Copy' }));
    await waitFor(() => expect(mocks.toast.error).toHaveBeenCalledWith(COPY_FAILED_TEXT));
    fireEvent.click(details().getByRole('button', { name: 'Open full output' }));
    expect(screen.getByRole('dialog', { name: 'Output of gol build' })).toHaveTextContent('ok <b>');
    vi.unstubAllGlobals();
  });

  it.each([
    { from: 'run', ended: false, want: WAITING_TEXT },
    { from: 'run', ended: true, want: NO_OUTPUT_TEXT },
    { from: 'done', ended: false, want: NO_OUTPUT_TEXT },
  ])('says "$want" for no output of $from', ({ from, ended, want }) => {
    mocks.output.mockReturnValue({ ...OUTPUT, lines: [], ended });
    renderTab(`/familiars?tab=jobs&job=${from}`);
    expect(details().getByLabelText('Output')).toHaveTextContent(want);
    expect(details().getByRole('button', { name: 'Copy' })).toBeDisabled();
  });

  it('says when lines were let go, and offers to try a failed stream again', () => {
    mocks.output.mockReturnValue({ ...OUTPUT, truncated: true, error: 'no pueue' });
    renderTab();
    expect(details().getByText(/last 5000 lines/)).toBeInTheDocument();
    fireEvent.click(details().getByRole('button', { name: 'Retry' }));
    expect(mocks.retry).toHaveBeenCalled();
  });

  it.each([
    { runtime: RUNTIME, want: 'pueue 4.0.5, ready' },
    { runtime: { present: true, running: false }, want: 'pueue, starts with the first job' },
    { runtime: { present: true, running: false, version: '5.0.0', reason: 'too new' }, want: 'pueue 5.0.0: too new' },
  ])('reads the runtime as $want', ({ runtime, want }) => {
    expect(runtimeText(runtime)).toBe(want);
  });

  it('counts the sessions, fixes and commands against their limits', () => {
    renderTab(undefined, [sessionJob(), sessionJob({ ...ENDED, id: 'old' }), fixJob(), running]);
    expect(screen.getByText(/^Sessions: 1 of \d+ · Fixes: 1 of \d+$/)).toBeInTheDocument();
    expect(screen.getByText(/^Commands: 1 of \d+ slots$/)).toBeInTheDocument();
  });

  it('shows an agent session: what it was started for and that it waits, without an output', () => {
    renderTab('/familiars?tab=jobs&job=ses&show=needs-you', [running, sessionJob()], { waiting: new Set(['s1']) });
    expect(rowsOf('Running')).toHaveLength(1);
    expect(details().getByRole('status')).toHaveTextContent('needs you');
    expect(details().getByText('Started for “Work on these with an agent”')).toBeInTheDocument();
    expect(details().getByText(/it goes on without this page/)).toBeInTheDocument();
    expect(details().queryByLabelText('Output')).toBeNull();
  });

  it.each([
    { what: 'one of Claude', change: {}, want: 'Resume goes on with this conversation, in the same checkout.' },
    { what: 'one of Copilot', change: { session: { tool: 'copilot', kind: 'x' } }, want: 'Copilot sessions cannot be resumed here.' },
    { what: 'one without an id', change: { session: { tool: 'claude', kind: 'x' } }, want: 'This session cannot be resumed from here.' },
  ] as const)('says whether an ended session can be resumed, for $what', ({ change, want }) => {
    renderTab(undefined, [sessionJob({ ...ENDED, ...change })]);
    expect(details().getByText(want)).toBeInTheDocument();
  });

  it('shows the output of a session that failed, which says why', () => {
    renderTab(undefined, [sessionJob({ ...ENDED, state: 'failed' })]);
    expect(details().getByLabelText('Output')).toBeInTheDocument();
  });

  it('leads from a fix to its pull request and the Security tab', () => {
    const prUrl = 'https://github.com/o/r/pull/88';
    renderTab(undefined, [fixJob({ ...ENDED, fix: { step: 6, prUrl } })]);
    expect(details().getByRole('link', { name: 'Review draft PR 88' })).toHaveAttribute('href', prUrl);
    expect(details().getByRole('link', { name: 'Open the Security tab' })).toHaveAttribute('href', '/repo/r1?tab=security');
    expect(details().getByLabelText('Output')).toBeInTheDocument();
  });

  it('has no pull request for a fix that has none yet, and no Security tab without a repository', () => {
    renderTab(undefined, [fixJob({ repoId: undefined })]);
    expect(details().getByRole('status')).toHaveTextContent('step 3 of 6: agent');
    expect(details().queryByRole('link')).toBeNull();
  });
});
