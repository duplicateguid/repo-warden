import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { api, type FixStatusHandlers } from '../../api/client';
import { useSecurityFix } from './useSecurityFix';

vi.mock('../../api/client', () => ({
  api: {
    getSecurityFixState: vi.fn(),
    triggerSecurityFix: vi.fn(),
    streamSecurityFixStatus: vi.fn(),
    cancelSecurityFix: vi.fn(),
    clearSecurityFixState: vi.fn(),
  },
}));

const REPO_ID = 'repo-1';
const FIRST_DELAY_MS = 1000;
const LONGEST_DELAY_MS = 30_000;
const STALL_MS = 5 * 60_000;
const SELECTED: ReadonlySet<string> = new Set(['CVE-2026-0001']);

const abort = vi.fn();

function connections(): number {
  return vi.mocked(api.streamSecurityFixStatus).mock.calls.length;
}

function stream(): Required<FixStatusHandlers> {
  return vi.mocked(api.streamSecurityFixStatus).mock.calls[connections() - 1][1] as Required<FixStatusHandlers>;
}

function advance(ms: number): void {
  act(() => { vi.advanceTimersByTime(ms); });
}

function renderFix() {
  return renderHook(() => useSecurityFix(REPO_ID, SELECTED));
}

/** Renders the hook with a fix that is running and being followed. */
async function renderRunning() {
  const rendered = renderFix();
  await act(async () => { await rendered.result.current.restore(() => false); });
  expect(connections()).toBe(1);
  return rendered;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.mocked(api.streamSecurityFixStatus).mockReturnValue(abort);
  vi.mocked(api.triggerSecurityFix).mockResolvedValue({ status: 'started' });
  vi.mocked(api.cancelSecurityFix).mockResolvedValue({ status: 'cancelled' });
  vi.mocked(api.clearSecurityFixState).mockResolvedValue({ status: 'cleared' });
  vi.mocked(api.getSecurityFixState).mockResolvedValue({ status: 'fixing', step: 3, output: ['one', 'two'] });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('following a fix whose stream breaks', () => {
  it('reconnects, and finishes the run on the new connection', async () => {
    const { result } = await renderRunning();

    act(() => stream().onError());
    expect(result.current.status).toBe('fixing');
    advance(FIRST_DELAY_MS - 1);
    expect(connections()).toBe(1);
    advance(1);
    expect(connections()).toBe(2);

    act(() => stream().onDone({ status: 'done', prURL: 'https://example.com/pr/1' }));
    expect(result.current.status).toBe('done');
    expect(result.current.prURL).toBe('https://example.com/pr/1');
    advance(STALL_MS);
    expect(connections()).toBe(2);
    expect(result.current.stalled).toBe(false);
  });

  it('waits longer after each failure, and starts over once the stream is alive', async () => {
    await renderRunning();

    for (const delay of [1000, 2000, 4000, 8000, 16_000, LONGEST_DELAY_MS, LONGEST_DELAY_MS]) {
      const before = connections();
      act(() => stream().onError());
      advance(delay - 1);
      expect(connections()).toBe(before);
      advance(1);
      expect(connections()).toBe(before + 1);
    }

    act(() => stream().onHeartbeat());
    act(() => stream().onError());
    const before = connections();
    advance(FIRST_DELAY_MS);
    expect(connections()).toBe(before + 1);
  });

  it('replaces the output each connection replays instead of repeating it', async () => {
    const { result } = await renderRunning();
    expect(result.current.output).toEqual(['one', 'two']);

    act(() => { ['one', 'two', 'three'].forEach(line => stream().onOutput(line)); });
    expect(result.current.output).toEqual(['one', 'two', 'three']);

    act(() => stream().onError());
    advance(FIRST_DELAY_MS);
    expect(result.current.output).toEqual(['one', 'two', 'three']);
    act(() => { ['one', 'two', 'three', 'four'].forEach(line => stream().onOutput(line)); });
    expect(result.current.output).toEqual(['one', 'two', 'three', 'four']);
  });

  it('warns that the fix is stalled while it cannot reconnect, until it does', async () => {
    const { result } = await renderRunning();
    vi.mocked(api.streamSecurityFixStatus).mockImplementation((_id, handlers) => {
      queueMicrotask(() => handlers.onError?.());
      return abort;
    });

    act(() => stream().onError());
    await act(async () => { await vi.advanceTimersByTimeAsync(STALL_MS); });
    expect(result.current.stalled).toBe(true);

    vi.mocked(api.streamSecurityFixStatus).mockReturnValue(abort);
    await act(async () => { await vi.advanceTimersByTimeAsync(LONGEST_DELAY_MS); });
    act(() => stream().onHeartbeat());
    expect(result.current.stalled).toBe(false);
  });

  it.each([
    ['unmounting', async ({ unmount }: ReturnType<typeof renderFix>) => unmount()],
    ['cancelling', async ({ result }: ReturnType<typeof renderFix>) => result.current.cancel()],
    ['clearing', async ({ result }: ReturnType<typeof renderFix>) => result.current.clear()],
  ])('stops reconnecting after %s', async (_name, leave) => {
    const rendered = await renderRunning();
    act(() => stream().onError());

    await act(async () => leave(rendered));
    advance(STALL_MS);

    expect(connections()).toBe(1);
  });

  it('retries at once on request, without a second connection from the pending retry', async () => {
    const { result } = await renderRunning();
    act(() => stream().onError());

    act(() => result.current.retryConnection());
    expect(connections()).toBe(2);
    advance(LONGEST_DELAY_MS);
    expect(connections()).toBe(2);
  });
});

describe('a fix that ended while its stream was down', () => {
  const failedState = {
    status: 'failed', step: 5, output: ['one', 'two', 'five'], error: 'still vulnerable', worktreePath: '/repo-security-fix',
  };

  function stepStates(result: ReturnType<typeof renderFix>['result']): string[] {
    return result.current.steps.map(step => step.status);
  }

  /** A followed fix at step 3 whose stream breaks and comes back. */
  async function renderReconnected() {
    const rendered = await renderRunning();
    act(() => stream().onStep({ step: 3, status: 'fixing', message: '' }));
    act(() => stream().onError());
    advance(FIRST_DELAY_MS);
    return rendered;
  }

  // The server sends such a connection the output and the end, but no step.
  function endWith(status: string, error?: string): Promise<void> {
    return act(async () => {
      stream().onOutput('one');
      stream().onDone({ status, error });
    });
  }

  it('shows the step that failed, not the last one seen', async () => {
    const { result } = await renderReconnected();
    vi.mocked(api.getSecurityFixState).mockResolvedValue(failedState);

    await endWith('failed', failedState.error);

    expect(result.current.status).toBe('failed');
    expect(result.current.failedStep).toBe(5);
    expect(stepStates(result)).toEqual(['complete', 'complete', 'complete', 'complete', 'failed', 'pending']);
    expect(result.current.output).toEqual(['one', 'two', 'five', 'Error: still vulnerable']);
    expect(result.current.worktreePath).toBe('/repo-security-fix');
  });

  it.each([
    ['its saved state is read', () => Promise.resolve({ status: 'done', step: 7, output: ['one'] })],
    ['its saved state cannot be read', () => Promise.reject(new Error('gone'))],
  ])('completes every step of a successful fix when %s', async (_name, readState) => {
    const { result } = await renderReconnected();
    vi.mocked(api.getSecurityFixState).mockImplementation(readState);

    await endWith('done');

    expect(result.current.status).toBe('done');
    expect(stepStates(result)).toEqual(Array(6).fill('complete'));
  });

  it('does not read the state when the connection reported the step itself', async () => {
    const { result } = await renderReconnected();
    vi.mocked(api.getSecurityFixState).mockClear();

    act(() => stream().onStep({ step: 5, status: 'verifying', message: '' }));
    await endWith('failed');

    expect(api.getSecurityFixState).not.toHaveBeenCalled();
    expect(result.current.failedStep).toBe(5);
  });

  it('keeps the end shown when the saved state is already of a newer run', async () => {
    const { result } = await renderReconnected();

    await endWith('failed', 'boom');

    expect(result.current.status).toBe('failed');
    expect(result.current.output).toEqual(['one', 'Error: boom']);
  });

  it('drops a state that arrives after the user has resumed the fix', async () => {
    const { result } = await renderReconnected();
    let respond: (state: typeof failedState) => void = () => {};
    vi.mocked(api.getSecurityFixState).mockReturnValue(new Promise((resolve) => { respond = resolve; }));
    vi.mocked(api.triggerSecurityFix).mockReturnValue(new Promise(() => {}));
    await endWith('failed');

    act(() => { void result.current.resume(); });
    await act(async () => respond(failedState));

    expect(result.current.status).toBe('creating_worktree');
    expect(result.current.failedStep).toBeUndefined();
  });
});

it('does not follow a fix that started after the tab was closed', async () => {
  let started: (value: { status: string }) => void = () => {};
  vi.mocked(api.triggerSecurityFix).mockReturnValue(new Promise((resolve) => { started = resolve; }));
  const { result, unmount } = renderFix();

  act(() => { void result.current.start(); });
  unmount();
  await act(async () => started({ status: 'started' }));

  expect(connections()).toBe(0);
});
