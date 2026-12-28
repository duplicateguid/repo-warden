import { StrictMode } from 'react';
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { NotificationData } from '../lib/notification-types';
import { useLiveRefresh } from './useLiveRefresh';
import { useNotifications } from './useNotifications';

/**
 * The notifications socket across a dropped connection and a StrictMode remount.
 * Only the REST calls are stubbed: the broadcast between `useNotifications` and
 * `useLiveRefresh` is the real one, since a reconnect has to cross it.
 */
const listNotifications = vi.hoisted(() => vi.fn());
vi.mock('../api/notifications', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/notifications')>()),
  listNotifications,
  getNotificationPreferences: vi.fn().mockRejectedValue(new Error('not needed')),
}));

const toastInfo = vi.hoisted(() => vi.fn());
vi.mock('sonner', () => ({ toast: { info: toastInfo } }));

const FIRST_DELAY_MS = 1000;

/** Like a browser, `close()` reports the close later, never from inside the call. */
class MockWebSocket {
  static instances: MockWebSocket[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((e: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  close = vi.fn(() => { queueMicrotask(() => this.onclose?.()); });
  constructor(readonly url: string) { MockWebSocket.instances.push(this); }
}

function socket(index: number): MockWebSocket {
  return MockWebSocket.instances[index];
}

function notification(id: string): NotificationData {
  return {
    id, type: 'system.notice', severity: 'info', title: id, timestamp: '2026-12-28T00:00:00.000Z', read: false,
  };
}

function snapshot(...ids: string[]) {
  return { notifications: ids.map(notification), total: ids.length, unreadCount: ids.length };
}

async function advance(ms: number): Promise<void> {
  await act(async () => { await vi.advanceTimersByTimeAsync(ms); });
}

function receive(target: MockWebSocket, id: string): void {
  act(() => target.onmessage?.({ data: JSON.stringify({ type: 'notification', data: notification(id) }) }));
}

/** Mounts the hook with its first socket open and its initial load finished. */
async function renderConnected() {
  const rendered = renderHook(() => useNotifications());
  await advance(0);
  act(() => socket(0).onopen?.());
  return rendered;
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  MockWebSocket.instances = [];
  vi.stubGlobal('WebSocket', MockWebSocket);
  listNotifications.mockResolvedValue(snapshot());
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  document.head.innerHTML = '';
});

describe('after the socket reconnects', () => {
  it('refetches the bell without showing it as loading', async () => {
    const { result } = await renderConnected();
    listNotifications.mockResolvedValue(snapshot('missed'));

    act(() => socket(0).onclose?.());
    expect(result.current.isConnected).toBe(false);
    await advance(FIRST_DELAY_MS);
    act(() => socket(1).onopen?.());
    expect(result.current.isLoading).toBe(false);
    await advance(0);

    expect(result.current.isConnected).toBe(true);
    expect(listNotifications).toHaveBeenCalledTimes(2);
    expect(result.current.notifications.map(n => n.id)).toEqual(['missed']);
  });

  it('refreshes every live-refresh subscriber once, but not on the first connection', async () => {
    const reloadCards = vi.fn();
    const reloadPullRequests = vi.fn();
    renderHook(() => useLiveRefresh(['refresh.complete'], reloadCards, { filter: () => false }));
    renderHook(() => useLiveRefresh(['refresh.pr.complete'], reloadPullRequests));
    await renderConnected();
    await advance(FIRST_DELAY_MS);
    expect(reloadCards).not.toHaveBeenCalled();
    expect(listNotifications).toHaveBeenCalledTimes(1);

    act(() => socket(0).onclose?.());
    await advance(FIRST_DELAY_MS);
    act(() => socket(1).onopen?.());
    await advance(FIRST_DELAY_MS);

    expect(reloadCards).toHaveBeenCalledTimes(1);
    expect(reloadPullRequests).toHaveBeenCalledTimes(1);
  });

  it('also refetches when the first attempt failed, since the views loaded before it', async () => {
    renderHook(() => useNotifications());
    await advance(0);

    act(() => socket(0).onerror?.());
    await advance(FIRST_DELAY_MS);
    act(() => socket(1).onopen?.());
    await advance(0);

    expect(listNotifications).toHaveBeenCalledTimes(2);
  });

  it('keeps a notification that arrives while the refetch is in flight', async () => {
    const { result } = await renderConnected();
    let respond: (value: ReturnType<typeof snapshot>) => void = () => {};
    listNotifications.mockReturnValue(new Promise((resolve) => { respond = resolve; }));

    act(() => socket(0).onclose?.());
    await advance(FIRST_DELAY_MS);
    act(() => socket(1).onopen?.());
    receive(socket(1), 'live');
    receive(socket(1), 'in-both');
    await act(async () => respond(snapshot('in-both', 'missed')));

    expect(result.current.notifications.map(n => n.id)).toEqual(['live', 'in-both', 'missed']);
  });

  it('ignores a slower, older response', async () => {
    let respondFirst: (value: ReturnType<typeof snapshot>) => void = () => {};
    listNotifications.mockReturnValueOnce(new Promise((resolve) => { respondFirst = resolve; }));
    const { result } = await renderConnected();
    listNotifications.mockResolvedValue(snapshot('current'));

    await act(async () => { await result.current.refresh(); });
    await act(async () => respondFirst(snapshot('old')));

    expect(result.current.notifications.map(n => n.id)).toEqual(['current']);
  });
});

it('does not reconnect after an unmount while waiting to retry', async () => {
  const { unmount } = await renderConnected();
  act(() => socket(0).onclose?.());

  unmount();
  await advance(60_000);

  expect(MockWebSocket.instances).toHaveLength(1);
});

describe('a daemon restart', () => {
  it('reads the new token when the socket is refused, and connects with it', async () => {
    document.head.innerHTML = '<meta name="arc-auth-token" content="old">';
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true, text: () => Promise.resolve('<head><meta name="arc-auth-token" content="new"></head>'),
    }));
    await renderConnected();
    expect(socket(0).url).toContain('token=old');

    act(() => socket(0).onclose?.());
    expect(fetch).not.toHaveBeenCalled();
    await advance(FIRST_DELAY_MS);
    act(() => socket(1).onclose?.());
    await advance(2 * FIRST_DELAY_MS);

    expect(fetch).toHaveBeenCalledTimes(1);
    expect(socket(2).url).toContain('token=new');
  });
});

describe('under StrictMode', () => {
  it('delivers notifications over one socket', async () => {
    listNotifications.mockResolvedValue(snapshot('stored'));
    const { result, unmount } = renderHook(() => useNotifications(), { wrapper: StrictMode });
    await advance(FIRST_DELAY_MS);

    // Mounted twice: the first socket is closed, and its late close event must
    // not be taken for a dropped connection.
    expect(MockWebSocket.instances).toHaveLength(2);
    expect(socket(0).close).toHaveBeenCalled();

    act(() => socket(1).onopen?.());
    receive(socket(1), 'live');
    expect(result.current.isConnected).toBe(true);
    expect(result.current.isLoading).toBe(false);
    expect(result.current.notifications.map(n => n.id)).toEqual(['live', 'stored']);
    expect(toastInfo).toHaveBeenCalledTimes(1);

    unmount();
    await advance(60_000);
    expect(MockWebSocket.instances).toHaveLength(2);
  });
});
