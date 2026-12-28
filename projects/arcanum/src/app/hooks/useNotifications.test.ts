import React from 'react';
import { act, render, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { NotificationData, NotificationPreferences } from '../lib/notification-types';
import { defaultNotificationPreferences } from '../lib/notification-types';
import { toastFnForSeverity } from './useNotificationAlerts';
import { useNotifications, type UseNotificationsReturn } from './useNotifications';
import { NotificationProvider, useNotificationContext } from '../context/NotificationContext';
import {
  resetNotificationPreferencesEditorState,
  useNotificationPreferencesEditor,
  type NotificationPreferencesEditor,
} from './useNotificationPreferencesEditor';

const apiMock = vi.hoisted(() => ({
  listNotifications: vi.fn(),
  markNotificationsRead: vi.fn(),
  markAllNotificationsRead: vi.fn(),
  deleteNotifications: vi.fn(),
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
  emitNotificationMessage: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({
  error: vi.fn(),
  warning: vi.fn(),
  success: vi.fn(),
  info: vi.fn(),
}));

vi.mock('../api/notifications', () => apiMock);

vi.mock('sonner', () => ({
  toast: toastMock,
}));

type SocketHandler<T> = ((event: T) => void) | null;

class MockWebSocket {
  static instances: MockWebSocket[] = [];

  onopen: SocketHandler<Event> = null;
  onmessage: SocketHandler<MessageEvent> = null;
  onclose: SocketHandler<CloseEvent> = null;
  onerror: SocketHandler<Event> = null;
  closed = false;
  close = vi.fn(() => {
    this.closed = true;
    this.onclose?.({} as CloseEvent);
  });

  constructor(readonly url: string) {
    MockWebSocket.instances.push(this);
  }
}

const defaultPrefs: NotificationPreferences = defaultNotificationPreferences();

const filteredNotificationType = 'system.notice';

function notification(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'refresh.complete',
    severity: 'info',
    title: 'Refresh finished',
    detail: 'Repository refreshed',
    timestamp: '2026-06-27T00:00:00.000Z',
    read: false,
    ...overrides,
  };
}

function listResponse(notifications: NotificationData[]) {
  return {
    notifications,
    total: notifications.length,
    unreadCount: notifications.filter(n => !n.read).length,
  };
}

function addAuthMeta(token: string): void {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', token);
  document.head.appendChild(meta);
}

function sendSocketMessage(socket: MockWebSocket, message: unknown): void {
  socket.onmessage?.({ data: JSON.stringify(message) } as MessageEvent);
}

async function renderLoaded(seed: NotificationData[] = []) {
  apiMock.listNotifications.mockResolvedValue(listResponse(seed));
  const rendered = renderHook(() => useNotifications());
  await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
  return rendered;
}

beforeEach(() => {
  vi.clearAllMocks();
  resetNotificationPreferencesEditorState();
  vi.stubGlobal('WebSocket', MockWebSocket);
  MockWebSocket.instances = [];
  document.head.innerHTML = '';
  Object.defineProperty(document, 'hidden', { configurable: true, value: false });
  apiMock.listNotifications.mockResolvedValue(listResponse([]));
  apiMock.getNotificationPreferences.mockResolvedValue(defaultPrefs);
  apiMock.markNotificationsRead.mockResolvedValue(undefined);
  apiMock.markAllNotificationsRead.mockResolvedValue(undefined);
  apiMock.deleteNotifications.mockResolvedValue(undefined);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('useNotifications', () => {
  it.each([
    ['error', toastMock.error],
    ['warning', toastMock.warning],
    ['success', toastMock.success],
    ['info', toastMock.info],
    ['unexpected', toastMock.info],
  ] as const)('maps %s severity to the expected toast function', (severity, expected) => {
    expect(toastFnForSeverity(severity as NotificationData['severity'])).toBe(expected);
  });

  it('loads initial data, preferences, opens an authenticated websocket, and cleans up', async () => {
    addAuthMeta('token-123');
    const initial = [
      notification({ id: 'n1', read: false }),
      notification({ id: 'n2', read: true, severity: 'warning' }),
    ];

    const rendered = await renderLoaded(initial);

    expect(apiMock.listNotifications).toHaveBeenCalledWith({ limit: 50 });
    expect(apiMock.getNotificationPreferences).toHaveBeenCalledTimes(1);
    expect(rendered.result.current.notifications).toHaveLength(2);
    expect(rendered.result.current.unreadCount).toBe(1);
    expect(MockWebSocket.instances[0].url).toContain('/ws/notifications?token=token-123');

    act(() => {
      MockWebSocket.instances[0].onopen?.({} as Event);
    });
    expect(rendered.result.current.isConnected).toBe(true);

    rendered.unmount();
    expect(MockWebSocket.instances[0].closed).toBe(true);
  });

  it('appends websocket notifications, emits events, and shows toast plus browser notifications', async () => {
    const browserNotifyPrefs: NotificationPreferences = {
      ...defaultNotificationPreferences(),
      desktopWhenHidden: true,
      digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
      categories: {
        ...defaultNotificationPreferences().categories,
        system: { enabled: true, minSeverity: 'info', includeSuccess: true, desktop: true },
      },
    };
    apiMock.getNotificationPreferences.mockResolvedValue(browserNotifyPrefs);
    const notificationCtor = vi.fn();
    Object.defineProperty(notificationCtor, 'permission', { configurable: true, value: 'granted' });
    vi.stubGlobal('Notification', notificationCtor);
    Object.defineProperty(document, 'hidden', { configurable: true, value: true });
    const rendered = await renderLoaded();

    act(() => {
      sendSocketMessage(MockWebSocket.instances[0], {
        type: 'notification',
        data: notification({
          id: 'notif-1',
          type: 'system.notice',
          severity: 'success',
          title: 'Update Ready',
          detail: 'Ship it',
        }),
      });
    });

    expect(apiMock.emitNotificationMessage).toHaveBeenCalledWith({
      type: 'notification',
      data: expect.objectContaining({ id: 'notif-1' }),
    });
    expect(rendered.result.current.notifications).toHaveLength(1);
    expect(rendered.result.current.unreadCount).toBe(1);
    expect(toastMock.success).toHaveBeenCalledWith('Update Ready', {
      description: 'Ship it',
      duration: 5000,
    });
    expect(notificationCtor).toHaveBeenCalledWith('Update Ready', {
      body: 'Ship it',
      tag: 'notif-1',
    });
  });

  it('ignores malformed messages, silent messages, duplicates, and panel-open toasts', async () => {
    const rendered = await renderLoaded();

    act(() => {
      rendered.result.current.setPanelOpen(true);
    });
    act(() => {
      sendSocketMessage(MockWebSocket.instances[0], {
        type: 'notification',
        data: notification({ id: 'visible-1', severity: 'warning' }),
      });
      sendSocketMessage(MockWebSocket.instances[0], {
        type: 'notification',
        data: notification({ id: 'visible-1', severity: 'warning' }),
      });
      sendSocketMessage(MockWebSocket.instances[0], {
        type: 'notification',
        data: notification({ id: 'silent-1', silent: true }),
      });
      MockWebSocket.instances[0].onmessage?.({ data: '{not-json' } as MessageEvent);
      sendSocketMessage(MockWebSocket.instances[0], { type: 'connected', data: null });
    });

    expect(rendered.result.current.notifications).toHaveLength(1);
    expect(rendered.result.current.unreadCount).toBe(1);
    expect(toastMock.warning).not.toHaveBeenCalled();

    act(() => {
      rendered.result.current.updatePreferences({ ...defaultPrefs, enabled: false });
    });
    expect(rendered.result.current.notifications).toEqual([]);
    expect(rendered.result.current.unreadCount).toBe(0);
  });

  it('optimistically marks and deletes notifications through the exported actions', async () => {
    const rendered = await renderLoaded([
      notification({ id: 'n1', read: false }),
      notification({ id: 'n2', read: false, severity: 'error' }),
    ]);

    await act(async () => {
      await rendered.result.current.markRead([]);
      await rendered.result.current.markRead(['n1']);
    });
    expect(apiMock.markNotificationsRead).toHaveBeenCalledWith(['n1']);
    expect(rendered.result.current.unreadCount).toBe(1);

    await act(async () => {
      await rendered.result.current.markAllRead();
    });
    expect(apiMock.markAllNotificationsRead).toHaveBeenCalledTimes(1);
    expect(rendered.result.current.unreadCount).toBe(0);

    await act(async () => {
      await rendered.result.current.deleteNotifications([]);
      await rendered.result.current.deleteNotifications(['n2']);
    });
    expect(apiMock.deleteNotifications).toHaveBeenCalledWith(['n2']);
    expect(rendered.result.current.notifications.map(n => n.id)).toEqual(['n1']);
  });

  it.each([
    ['markRead', () => apiMock.markNotificationsRead.mockRejectedValueOnce(new Error('mark failed')), async (rendered: Awaited<ReturnType<typeof renderLoaded>>) => rendered.result.current.markRead(['n1'])],
    ['markAllRead', () => apiMock.markAllNotificationsRead.mockRejectedValueOnce(new Error('all failed')), async (rendered: Awaited<ReturnType<typeof renderLoaded>>) => rendered.result.current.markAllRead()],
    ['deleteNotifications', () => apiMock.deleteNotifications.mockRejectedValueOnce(new Error('delete failed')), async (rendered: Awaited<ReturnType<typeof renderLoaded>>) => rendered.result.current.deleteNotifications(['n1'])],
  ] as const)('refreshes after %s failures', async (_name, rejectAction, runAction) => {
    rejectAction();
    const rendered = await renderLoaded([notification({ id: 'n1', read: false })]);

    await act(async () => {
      await runAction(rendered);
    });

    expect(apiMock.listNotifications).toHaveBeenCalledTimes(2);
  });

  it('keeps defaults when initial requests fail and reconnects after socket failures', async () => {
    vi.useFakeTimers();
    apiMock.listNotifications.mockRejectedValue(new Error('load failed'));
    apiMock.getNotificationPreferences.mockRejectedValue(new Error('prefs failed'));
    const rendered = renderHook(() => useNotifications());

    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(rendered.result.current.isLoading).toBe(false);
    expect(rendered.result.current.preferences).toEqual(defaultPrefs);

    act(() => {
      MockWebSocket.instances[0].onopen?.({} as Event);
      MockWebSocket.instances[0].onclose?.({} as CloseEvent);
    });
    expect(rendered.result.current.isConnected).toBe(false);

    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(MockWebSocket.instances).toHaveLength(2);

    act(() => {
      MockWebSocket.instances[1].onerror?.({} as Event);
    });
    expect(MockWebSocket.instances[1].close).toHaveBeenCalledTimes(1);

    rendered.unmount();
  });

  describe('before preferences load', () => {
    const filteredEvent = notification({
      id: 's1',
      type: filteredNotificationType,
      severity: 'info',
      title: 'System notice',
      detail: 'Take a look',
    });
    const digestibleEvent = notification({
      id: 'r1',
      type: 'refresh.complete',
      severity: 'warning',
      title: 'Refresh finished',
      detail: 'Repository refreshed',
    });

    async function renderWithFailedPreferences() {
      apiMock.getNotificationPreferences.mockRejectedValue(new Error('prefs failed'));
      const rendered = await renderLoaded();
      await act(async () => { await Promise.resolve(); });
      return rendered;
    }

    it.each([
      ['an informational event', filteredEvent, toastMock.info],
      ['an event the placeholder would digest', digestibleEvent, toastMock.warning],
    ] as const)('fails open on %s when the preferences fetch fails', async (_name, notif, expectedToast) => {
      const rendered = await renderWithFailedPreferences();

      act(() => {
        sendSocketMessage(MockWebSocket.instances[0], { type: 'notification', data: notif });
      });

      expect(expectedToast).toHaveBeenCalledWith(notif.title, {
        description: notif.detail,
        duration: 5000,
      });
      expect(rendered.result.current.notifications.map(n => n.id)).toEqual([notif.id]);
      expect(rendered.result.current.unreadCount).toBe(1);
    });

    it('does not raise a desktop popup from the placeholder policy', async () => {
      const notificationCtor = vi.fn();
      Object.defineProperty(notificationCtor, 'permission', { configurable: true, value: 'granted' });
      vi.stubGlobal('Notification', notificationCtor);
      Object.defineProperty(document, 'hidden', { configurable: true, value: true });
      await renderWithFailedPreferences();

      act(() => {
        sendSocketMessage(MockWebSocket.instances[0], { type: 'notification', data: digestibleEvent });
      });

      expect(toastMock.warning).toHaveBeenCalledTimes(1);
      expect(notificationCtor).not.toHaveBeenCalled();
    });

    it('applies the server policy once preferences arrive', async () => {
      apiMock.getNotificationPreferences.mockResolvedValue({ ...defaultPrefs, mutedTypes: [filteredNotificationType] });
      const rendered = await renderLoaded();
      await act(async () => { await Promise.resolve(); });

      act(() => {
        sendSocketMessage(MockWebSocket.instances[0], { type: 'notification', data: filteredEvent });
        sendSocketMessage(MockWebSocket.instances[0], { type: 'notification', data: digestibleEvent });
      });

      // The muted event is filtered, and the other event is digested.
      expect(toastMock.info).not.toHaveBeenCalled();
      expect(toastMock.warning).not.toHaveBeenCalled();
      expect(rendered.result.current.notifications.map(n => n.id)).toEqual(['r1']);
    });
  });
});

/**
 * The provider issues its own preferences read at mount. That read has to share
 * the editor's ordering domain: without it, a slow provider GET can resolve
 * after an editor PUT has already been applied and overwrite the live context
 * with the pre-save snapshot it captured.
 */
describe('provider preference read ordering', () => {
  const stalePrefs: NotificationPreferences = {
    ...defaultNotificationPreferences(),
    mutedTypes: ['pre-save-snapshot'],
  };
  const editedPrefs: NotificationPreferences = {
    ...defaultNotificationPreferences(),
    enabled: false,
  };
  const savedPrefs: NotificationPreferences = {
    ...defaultNotificationPreferences(),
    enabled: false,
    mutedTypes: ['normalised-by-server'],
  };

  let ctx: UseNotificationsReturn | null = null;
  let editor: NotificationPreferencesEditor | null = null;

  function ContextProbe(): null {
    ctx = useNotificationContext();
    return null;
  }

  function EditorProbe(): null {
    editor = useNotificationPreferencesEditor();
    return null;
  }

  function tree(withEditor: boolean): React.ReactElement {
    return React.createElement(
      NotificationProvider,
      null,
      React.createElement(ContextProbe, { key: 'ctx' }),
      withEditor ? React.createElement(EditorProbe, { key: 'editor' }) : null,
    );
  }

  /** Let every already-settled microtask link in the shared chain run. */
  async function flush(): Promise<void> {
    await act(async () => {
      for (let i = 0; i < 20; i++) await Promise.resolve();
    });
  }

  beforeEach(() => {
    ctx = null;
    editor = null;
  });

  it('discards a slow provider read that a completed save has superseded', async () => {
    let resolveProviderRead!: (prefs: NotificationPreferences) => void;
    const providerRead = new Promise<NotificationPreferences>((res) => { resolveProviderRead = res; });
    let readCall = 0;
    // The provider mounts first, so its read is the first call; every later
    // read (the editor's own load) settles immediately.
    apiMock.getNotificationPreferences.mockImplementation(() => {
      readCall++;
      return readCall === 1 ? providerRead : Promise.resolve(defaultPrefs);
    });
    apiMock.updateNotificationPreferences.mockResolvedValue(savedPrefs);

    const view = render(tree(false));
    await flush();
    expect(apiMock.getNotificationPreferences).toHaveBeenCalledTimes(1);

    view.rerender(tree(true));
    await flush();

    act(() => { editor?.save(editedPrefs); });
    await flush();

    // The provider's snapshot predates the save, so it must never land.
    resolveProviderRead(stalePrefs);
    await flush();

    expect(ctx?.preferences).not.toEqual(stalePrefs);
    expect(ctx?.preferences).toEqual(savedPrefs);
    expect(editor?.prefs).toEqual(savedPrefs);

    view.unmount();
  });
});
