import { describe, it, expect, vi, beforeEach } from 'vitest';
import { act, render, screen, fireEvent, waitFor } from '@testing-library/react';
import { RebaseAssistProvider } from './RebaseAssistContext';
import { AGENT_AT_WORK, CANCEL_AGENT, RebaseAssistNote } from '../components/RebaseAssistNote';
import type { RebaseAssistJob } from '../api/client';
import type { NotificationData } from '../lib/notification-types';

const apiMock = vi.hoisted(() => ({ getRebaseAssist: vi.fn(), cancelRebaseAssist: vi.fn() }));
const toastMock = vi.hoisted(() => ({ error: vi.fn() }));
const live = vi.hoisted(() => ({ handler: (_n: NotificationData | null) => {} }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));
vi.mock('../hooks/useLiveRefresh', () => ({
  useLiveRefresh: (_types: string[], handler: (n: NotificationData | null) => void) => { live.handler = handler; },
}));

const REPO = 'r1';
const STARTED = '2026-12-30T10:00:00Z';

function job(status: RebaseAssistJob['status'], startedAt = STARTED): RebaseAssistJob {
  return { repoId: REPO, status, branch: 'topic', files: ['a.go'], agentCli: 'claude', model: '', output: [], error: '', startedAt };
}

function renderNote(branch = 'HEAD') {
  return render(
    <RebaseAssistProvider repositories={[{ id: REPO, branch }]}>
      <RebaseAssistNote repoId={REPO} />
    </RebaseAssistProvider>,
  );
}

const emit = (repoId?: string) => act(async () => { live.handler(repoId ? ({ repoId } as NotificationData) : null); });

beforeEach(() => {
  vi.resetAllMocks();
  apiMock.getRebaseAssist.mockResolvedValue({ job: job('resolving') });
  apiMock.cancelRebaseAssist.mockResolvedValue({ job: job('resolving') });
});

describe('RebaseAssistProvider', () => {
  it.each([
    { status: 'queued' as const, shown: true },
    { status: 'resolving' as const, shown: true },
    { status: 'ended' as const, shown: false },
    { status: 'failed' as const, shown: false },
    { status: 'stopped' as const, shown: false },
  ])('shows a $status job: $shown', async ({ status, shown }) => {
    apiMock.getRebaseAssist.mockResolvedValue({ job: job(status) });
    renderNote();
    await act(async () => {});
    expect(screen.queryByText(AGENT_AT_WORK) !== null).toBe(shown);
  });

  it('asks nothing about a repository that is on a branch, until an event names it', async () => {
    renderNote('main');
    expect(apiMock.getRebaseAssist).not.toHaveBeenCalled();
    await emit(REPO);
    expect(await screen.findByText(AGENT_AT_WORK)).toBeInTheDocument();
  });

  it('drops the note once the server reports no job, also after a reconnect', async () => {
    renderNote('main');
    await emit(REPO);
    apiMock.getRebaseAssist.mockResolvedValue({});
    await emit();
    await waitFor(() => expect(screen.queryByText(AGENT_AT_WORK)).not.toBeInTheDocument());
  });

  it('ignores an answer that a later read has overtaken', async () => {
    let answer: (value: unknown) => void = () => {};
    apiMock.getRebaseAssist.mockReturnValueOnce(new Promise((resolve) => { answer = resolve; }));
    apiMock.getRebaseAssist.mockResolvedValue({});
    renderNote();
    await emit(REPO);
    await act(async () => { answer({ job: job('resolving') }); });
    expect(screen.queryByText(AGENT_AT_WORK)).not.toBeInTheDocument();
  });

  it('keeps quiet when a job cannot be read', async () => {
    apiMock.getRebaseAssist.mockRejectedValue(new Error('down'));
    renderNote();
    await act(async () => {});
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(toastMock.error).not.toHaveBeenCalled();
  });

  it('cancels the agent and says so until a new job starts', async () => {
    renderNote();
    fireEvent.click(await screen.findByRole('button', { name: CANCEL_AGENT }));
    await act(async () => {});
    expect(apiMock.cancelRebaseAssist).toHaveBeenCalledWith(REPO);
    expect(screen.getByRole('button', { name: CANCEL_AGENT })).toBeDisabled();

    apiMock.getRebaseAssist.mockResolvedValue({ job: job('queued', '2026-12-30T11:00:00Z') });
    await emit(REPO);
    expect(screen.getByRole('button', { name: CANCEL_AGENT })).toBeEnabled();
  });

  it('shows the message of the server when a cancel is refused', async () => {
    apiMock.cancelRebaseAssist.mockRejectedValue(new Error('no agent is at work'));
    renderNote();
    fireEvent.click(await screen.findByRole('button', { name: CANCEL_AGENT }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to cancel the agent: no agent is at work'));
    expect(screen.getByRole('button', { name: CANCEL_AGENT })).toBeEnabled();
  });
});

describe('RebaseAssistNote without a provider', () => {
  it('draws nothing', () => {
    const { container } = render(<RebaseAssistNote repoId={REPO} />);
    expect(container).toBeEmptyDOMElement();
  });
});
