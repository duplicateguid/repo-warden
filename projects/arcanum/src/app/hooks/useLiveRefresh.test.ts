import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { NOTIFICATIONS_RECONNECTED, type NotificationData } from '../lib/notification-types';
import { useLiveRefresh } from './useLiveRefresh';

const notificationApiMock = vi.hoisted(() => ({
  subscribeToNotificationMessages: vi.fn(),
}));

vi.mock('../api/notifications', () => notificationApiMock);

type NotificationMessage = { type: string; data: unknown };

let subscribedCallback: ((message: NotificationMessage) => void) | undefined;
let unsubscribe: ReturnType<typeof vi.fn>;

function notification(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'refresh.complete',
    severity: 'info',
    title: 'Refresh complete',
    timestamp: '2026-06-30T20:00:00.000Z',
    read: false,
    ...overrides,
  };
}

function send(message: NotificationMessage): void {
  if (!subscribedCallback) throw new Error('notification callback was not subscribed');
  subscribedCallback(message);
}

function setDocumentHidden(hidden: boolean): void {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  setDocumentHidden(false);
  subscribedCallback = undefined;
  unsubscribe = vi.fn();
  notificationApiMock.subscribeToNotificationMessages.mockImplementation((callback: (message: NotificationMessage) => void) => {
    subscribedCallback = callback;
    return unsubscribe;
  });
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('useLiveRefresh', () => {
  it('does not subscribe when disabled or when no event types are provided', () => {
    const handler = vi.fn();

    renderHook(() => useLiveRefresh(['refresh.complete'], handler, { enabled: false }));
    renderHook(() => useLiveRefresh([], handler));

    expect(notificationApiMock.subscribeToNotificationMessages).not.toHaveBeenCalled();
  });

  it('filters notification messages and debounces the latest matching payload', () => {
    const handler = vi.fn();
    const filter = vi.fn((data: NotificationData) => data.repoId === 'repo-a');
    renderHook(() => useLiveRefresh(['refresh.complete', 'security.done'], handler, { debounceMs: 100, filter }));

    act(() => {
      send({ type: 'connected', data: notification() });
      send({ type: 'notification', data: null });
      send({ type: 'notification', data: { id: 'missing-type' } });
      send({ type: 'notification', data: notification({ id: 'ignored-type', type: 'command.done', repoId: 'repo-a' }) });
      send({ type: 'notification', data: notification({ id: 'ignored-repo', repoId: 'repo-b' }) });
      send({ type: 'notification', data: notification({ id: 'first', repoId: 'repo-a' }) });
      send({ type: 'notification', data: notification({ id: 'latest', repoId: 'repo-a', type: 'security.done' }) });
      vi.advanceTimersByTime(99);
    });

    expect(handler).not.toHaveBeenCalled();
    expect(filter).toHaveBeenCalledTimes(3);

    act(() => {
      vi.advanceTimersByTime(1);
    });

    expect(handler).toHaveBeenCalledTimes(1);
    expect(handler).toHaveBeenCalledWith(expect.objectContaining({ id: 'latest', type: 'security.done' }));
  });

  it('uses the latest handler and filter refs without resubscribing', () => {
    const firstHandler = vi.fn();
    const latestHandler = vi.fn();
    const firstFilter = vi.fn(() => false);
    const latestFilter = vi.fn(() => true);

    const { rerender } = renderHook(
      (props: { handler: (data: NotificationData | null) => void; filter: (data: NotificationData) => boolean }) => (
        useLiveRefresh(['refresh.complete'], props.handler, { debounceMs: 25, filter: props.filter })
      ),
      { initialProps: { handler: firstHandler, filter: firstFilter } },
    );

    rerender({ handler: latestHandler, filter: latestFilter });
    act(() => {
      send({ type: 'notification', data: notification({ id: 'after-rerender' }) });
      vi.advanceTimersByTime(25);
    });

    expect(notificationApiMock.subscribeToNotificationMessages).toHaveBeenCalledTimes(1);
    expect(firstFilter).not.toHaveBeenCalled();
    expect(latestFilter).toHaveBeenCalledTimes(1);
    expect(firstHandler).not.toHaveBeenCalled();
    expect(latestHandler).toHaveBeenCalledWith(expect.objectContaining({ id: 'after-rerender' }));
  });

  it('defers visible-gated refreshes until the document becomes visible', () => {
    const handler = vi.fn();
    const addListener = vi.spyOn(document, 'addEventListener');
    const removeListener = vi.spyOn(document, 'removeEventListener');
    setDocumentHidden(true);

    const { unmount } = renderHook(() => useLiveRefresh(['refresh.complete'], handler, { debounceMs: 50, visibilityGated: true }));

    act(() => {
      send({ type: 'notification', data: notification({ id: 'hidden-refresh' }) });
      vi.advanceTimersByTime(100);
    });
    expect(handler).not.toHaveBeenCalled();

    setDocumentHidden(false);
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
      vi.advanceTimersByTime(50);
    });

    expect(handler).toHaveBeenCalledWith(expect.objectContaining({ id: 'hidden-refresh' }));
    unmount();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(addListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function));
    expect(removeListener).toHaveBeenCalledWith('visibilitychange', expect.any(Function));
  });

  it('unsubscribes and cancels a pending debounce timer on cleanup', () => {
    const handler = vi.fn();
    const { unmount } = renderHook(() => useLiveRefresh(['refresh.complete'], handler, { debounceMs: 100 }));

    act(() => {
      send({ type: 'notification', data: notification({ id: 'pending' }) });
    });
    unmount();
    act(() => {
      vi.advanceTimersByTime(100);
    });

    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(handler).not.toHaveBeenCalled();
  });

  it.each([
    ['before', (reconnect: () => void, event: () => void) => { reconnect(); event(); }],
    ['after', (reconnect: () => void, event: () => void) => { event(); reconnect(); }],
  ])('passes null for a reconnect that comes %s a matching event, whatever the filter', (_order, sendBoth) => {
    const handler = vi.fn();
    const filter = vi.fn((data: NotificationData) => data.repoId === 'repo-a');
    renderHook(() => useLiveRefresh(['refresh.complete'], handler, { debounceMs: 100, filter }));

    act(() => {
      sendBoth(
        () => send({ type: NOTIFICATIONS_RECONNECTED, data: null }),
        () => send({ type: 'notification', data: notification({ repoId: 'repo-a' }) }),
      );
      vi.advanceTimersByTime(100);
    });
    expect(handler.mock.calls).toEqual([[null]]);

    // The next event is reported as usual.
    act(() => {
      send({ type: 'notification', data: notification({ id: 'later', repoId: 'repo-a' }) });
      vi.advanceTimersByTime(100);
    });
    expect(handler).toHaveBeenLastCalledWith(expect.objectContaining({ id: 'later' }));
  });

  it('holds a reconnect back while the tab is hidden', () => {
    const handler = vi.fn();
    setDocumentHidden(true);
    renderHook(() => useLiveRefresh(['refresh.complete'], handler, { debounceMs: 50, visibilityGated: true }));

    act(() => {
      send({ type: NOTIFICATIONS_RECONNECTED, data: null });
      vi.advanceTimersByTime(100);
    });
    expect(handler).not.toHaveBeenCalled();

    setDocumentHidden(false);
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
      vi.advanceTimersByTime(50);
    });
    expect(handler.mock.calls).toEqual([[null]]);
  });
});
