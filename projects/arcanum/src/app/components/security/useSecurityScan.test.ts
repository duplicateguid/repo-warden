import { StrictMode } from 'react';
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { emitNotificationMessage } from '../../api/notifications';
import { api } from '../../api/client';
import { NOTIFICATIONS_RECONNECTED } from '../../lib/notification-types';
import type { ScanResult } from './types';
import { useSecurityScan } from './useSecurityScan';

vi.mock('../../api/client', () => ({
  api: {
    getSecurityResults: vi.fn(),
    getSecurityStatus: vi.fn(),
    triggerSecurityScan: vi.fn(),
  },
}));

const REPO_ID = 'repo-1';
const POLL_MS = 2000;
const cached = { repoId: REPO_ID, status: 'complete', scannedAt: 'before' } as ScanResult;
const fresh = { ...cached, scannedAt: 'after' };

function respondStatus(status: string): void {
  vi.mocked(api.getSecurityStatus).mockResolvedValue({ status, repoId: REPO_ID });
}

/** Makes the next status request wait, and returns the function that answers it. */
function holdStatus(): (status: string) => Promise<void> {
  let respond: (value: { status: string; repoId: string }) => void = () => {};
  vi.mocked(api.getSecurityStatus).mockReturnValueOnce(new Promise((resolve) => { respond = resolve; }));
  return (status) => act(async () => respond({ status, repoId: REPO_ID }));
}

async function advance(ms: number): Promise<void> {
  await act(async () => { await vi.advanceTimersByTimeAsync(ms); });
}

/** Renders the hook with a scan that is running and being polled. */
async function renderScanning() {
  respondStatus('scanning');
  const rendered = renderHook(() => useSecurityScan(REPO_ID), { wrapper: StrictMode });
  await act(async () => { await rendered.result.current.restore(() => false); });
  expect(rendered.result.current.status).toBe('scanning');
  vi.mocked(api.getSecurityStatus).mockClear();
  return rendered;
}

async function reconnect(): Promise<void> {
  act(() => emitNotificationMessage({ type: NOTIFICATIONS_RECONNECTED, data: null }));
  await advance(300);
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  vi.mocked(api.getSecurityStatus).mockReset();
  vi.mocked(api.getSecurityResults).mockResolvedValue(cached);
  vi.mocked(api.triggerSecurityScan).mockResolvedValue({ status: 'started' });
});

afterEach(() => {
  vi.useRealTimers();
});

describe('polling a running scan', () => {
  it('goes on after failed polls, and loads the results at the end', async () => {
    const { result } = await renderScanning();
    vi.mocked(api.getSecurityStatus).mockRejectedValue(new Error('daemon restarting'));
    await advance(3 * POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(3);
    expect(result.current.status).toBe('scanning');

    respondStatus('complete');
    vi.mocked(api.getSecurityResults).mockResolvedValue(fresh);
    await advance(POLL_MS);
    expect(result.current.status).toBe('complete');
    expect(result.current.result).toEqual(fresh);

    await advance(5 * POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(4);
  });

  it('sends no new poll while one is waiting for an answer', async () => {
    await renderScanning();
    const respond = holdStatus();
    await advance(5 * POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(1);

    await respond('scanning');
    await advance(POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(2);
  });

  it('ignores an answer that arrives after cancelling', async () => {
    const { result } = await renderScanning();
    const respond = holdStatus();
    await advance(POLL_MS);

    act(() => result.current.cancel());
    await respond('scanning');

    expect(result.current.status).toBe('idle');
    await advance(5 * POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(1);
  });

  it('never starts for a scan that was triggered before the tab was closed', async () => {
    respondStatus('scanning');
    let started: (value: { status: string }) => void = () => {};
    vi.mocked(api.triggerSecurityScan).mockReturnValue(new Promise((resolve) => { started = resolve; }));
    const { result, unmount } = renderHook(() => useSecurityScan(REPO_ID));

    act(() => { void result.current.trigger(); });
    unmount();
    await act(async () => started({ status: 'started' }));
    await advance(5 * POLL_MS);

    expect(api.getSecurityStatus).not.toHaveBeenCalled();
  });
});

describe('after the notifications socket reconnects', () => {
  it('goes on polling a scan that is still running', async () => {
    const { result } = await renderScanning();

    await reconnect();
    expect(result.current.status).toBe('scanning');

    respondStatus('complete');
    vi.mocked(api.getSecurityResults).mockResolvedValue(fresh);
    await advance(POLL_MS);
    expect(result.current.result).toEqual(fresh);
  });

  it('loads the results of a scan that ended while disconnected', async () => {
    const { result } = await renderScanning();
    respondStatus('complete');
    vi.mocked(api.getSecurityResults).mockResolvedValue(fresh);

    await reconnect();
    expect(result.current.status).toBe('complete');
    expect(result.current.result).toEqual(fresh);
    await advance(5 * POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(1);
  });

  it('leaves the display alone when the status cannot be read', async () => {
    const { result } = await renderScanning();
    vi.mocked(api.getSecurityStatus).mockRejectedValueOnce(new Error('not yet'));

    await reconnect();
    expect(result.current.status).toBe('scanning');
    await advance(POLL_MS);
    expect(api.getSecurityStatus).toHaveBeenCalledTimes(2);
  });

  it('ignores a status older than a scan the user has just started', async () => {
    respondStatus('idle');
    const { result } = renderHook(() => useSecurityScan(REPO_ID));
    const respond = holdStatus();
    await reconnect();
    await act(async () => { await result.current.trigger(); });

    await respond('idle');

    expect(result.current.status).toBe('building');
  });
});

it('shows new results as soon as a finished scan is announced', async () => {
  const { result } = await renderScanning();
  vi.mocked(api.getSecurityResults).mockResolvedValue(fresh);

  act(() => emitNotificationMessage({
    type: 'notification',
    data: {
      id: 'n1', type: 'security.scan.complete', severity: 'info', title: 'done', timestamp: '', read: false, repoId: REPO_ID,
    },
  }));
  await advance(300);

  expect(result.current.result).toEqual(fresh);
  await advance(5 * POLL_MS);
  expect(api.getSecurityStatus).not.toHaveBeenCalled();
});
