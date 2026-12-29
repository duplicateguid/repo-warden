import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useNotifications } from './useNotifications';

/**
 * A transport signal is sent with `push: true` even when the master toggle is off,
 * because it bypasses the preferences. That is only safe while no consumer reads
 * `push: true` as "show the user something", which this asserts:
 * `visibleNotificationFromMessage` returns null for a silent event, so it reaches
 * neither the panel, the toast nor the unread count.
 */

const apiMock = vi.hoisted(() => ({
  listNotifications: vi.fn(),
  markNotificationsRead: vi.fn(),
  markAllNotificationsRead: vi.fn(),
  deleteNotifications: vi.fn(),
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
  emitNotificationMessage: vi.fn(),
  subscribeToNotificationMessages: vi.fn(() => () => undefined),
  sendTestNotification: vi.fn(),
}));
vi.mock('../api/notifications', () => apiMock);

const toastMock = vi.hoisted(() => ({
  error: vi.fn(), warning: vi.fn(), success: vi.fn(), info: vi.fn(),
}));
vi.mock('sonner', () => ({ toast: toastMock }));

class MockWebSocket {
  static instances: MockWebSocket[] = [];
  onopen: ((e: Event) => void) | null = null;
  onmessage: ((e: MessageEvent) => void) | null = null;
  onclose: ((e: CloseEvent) => void) | null = null;
  onerror: ((e: Event) => void) | null = null;
  close = vi.fn();
  constructor(readonly url: string) { MockWebSocket.instances.push(this); }
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal('WebSocket', MockWebSocket);
  MockWebSocket.instances = [];
  apiMock.listNotifications.mockResolvedValue({ notifications: [], total: 0, unreadCount: 0 });
  apiMock.getNotificationPreferences.mockRejectedValue(new Error('not needed'));
});

describe('a pushable silent signal never becomes user-visible', () => {
  it.each([
    ['system.update'],
    ['security.scan.complete'],
    ['refresh.pr.complete'],
  ])('%s with push:true raises no toast, no bell entry, no unread count', async (type) => {
    const notificationCtor = vi.fn();
    Object.defineProperty(notificationCtor, 'permission', { configurable: true, value: 'granted' });
    vi.stubGlobal('Notification', notificationCtor);
    Object.defineProperty(document, 'hidden', { configurable: true, value: true });

    const rendered = renderHook(() => useNotifications());
    await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));

    act(() => {
      MockWebSocket.instances[0].onmessage?.({
        data: JSON.stringify({
          type: 'notification',
          // What the server now sends for transport with the master toggle off.
          push: true,
          inbox: false,
          data: {
            id: `sig-${type}`, type, severity: 'info', title: 'signal',
            timestamp: '2026-08-27T00:00:00.000Z', read: false, silent: true,
          },
        }),
      } as MessageEvent);
    });

    expect(rendered.result.current.notifications).toEqual([]);
    expect(rendered.result.current.unreadCount).toBe(0);
    expect(toastMock.info).not.toHaveBeenCalled();
    expect(toastMock.warning).not.toHaveBeenCalled();
    expect(toastMock.error).not.toHaveBeenCalled();
    expect(toastMock.success).not.toHaveBeenCalled();
    expect(notificationCtor).not.toHaveBeenCalled();

    rendered.unmount();
  });
});
