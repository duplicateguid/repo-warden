import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { NotificationPreferences } from '../lib/notification-types';
import { defaultNotificationPreferences } from '../lib/notification-types';
import {
  deleteNotifications,
  emitNotificationMessage,
  getNotificationMetadata,
  getNotificationPreferences,
  getUnreadCount,
  listNotifications,
  markAllNotificationsRead,
  markNotificationsRead,
  subscribeToNotificationMessages,
  updateNotificationPreferences,
} from './notifications';

function jsonResponse(data: unknown, init: Partial<Response> = {}): Response {
  return {
    ok: init.ok ?? true,
    status: init.status ?? 200,
    json: vi.fn().mockResolvedValue(data),
    text: vi.fn().mockResolvedValue(''),
  } as unknown as Response;
}

function emptyResponse(): Response {
  return jsonResponse(undefined, { status: 204 });
}

function errorResponse(status: number, body = ''): Response {
  return {
    ok: false,
    status,
    json: vi.fn(),
    text: vi.fn().mockResolvedValue(body),
  } as unknown as Response;
}

function rejectingTextErrorResponse(status: number): Response {
  return {
    ok: false,
    status,
    json: vi.fn(),
    text: vi.fn().mockRejectedValue(new Error('cannot read body')),
  } as unknown as Response;
}

function stubFetch(response: Response) {
  const fetchMock = vi.fn().mockResolvedValue(response);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function setAuthToken(token: string): HTMLMetaElement {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', token);
  document.head.appendChild(meta);
  return meta;
}

const prefs: NotificationPreferences = {
  ...defaultNotificationPreferences(),
  mutedTypes: ['refresh.complete'],
};

beforeEach(() => {
  document.head.innerHTML = '';
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('notification message events', () => {
  it('emits messages to subscribers and removes listeners on unsubscribe', () => {
    const listener = vi.fn();
    const unsubscribe = subscribeToNotificationMessages(listener);

    emitNotificationMessage({ type: 'notification', data: { id: 'n1' } });
    unsubscribe();
    emitNotificationMessage({ type: 'notification', data: { id: 'n2' } });

    expect(listener).toHaveBeenCalledTimes(1);
    expect(listener).toHaveBeenCalledWith({ type: 'notification', data: { id: 'n1' } });
  });
});

describe('notification REST endpoints', () => {
  it('lists notifications with query parameters and bearer auth', async () => {
    setAuthToken('secret-token');
    const response = { notifications: [], total: 0, unreadCount: 0 };
    const fetchMock = stubFetch(jsonResponse(response));

    await expect(listNotifications({
      category: 'security',
      read: false,
      limit: 25,
      offset: 50,
    })).resolves.toBe(response);

    expect(fetchMock).toHaveBeenCalledWith('/api/notifications?category=security&read=false&limit=25&offset=50', {
      headers: {
        'Content-Type': 'application/json',
        Authorization: 'Bearer secret-token',
      },
    });
  });

  it('lists notifications without optional query parameters or auth', async () => {
    const response = { notifications: [], total: 0, unreadCount: 0 };
    const fetchMock = stubFetch(jsonResponse(response));

    await expect(listNotifications()).resolves.toBe(response);

    expect(fetchMock).toHaveBeenCalledWith('/api/notifications', {
      headers: { 'Content-Type': 'application/json' },
    });
  });

  it.each([
    ['markNotificationsRead', () => markNotificationsRead(['n1', 'n2']), '/api/notifications/read', 'POST', { ids: ['n1', 'n2'] }],
    ['deleteNotifications', () => deleteNotifications(['n3']), '/api/notifications', 'DELETE', { ids: ['n3'] }],
  ] as const)('sends the expected body for %s', async (_name, action, path, method, body) => {
    const fetchMock = stubFetch(emptyResponse());

    await expect(action()).resolves.toBeUndefined();

    expect(fetchMock).toHaveBeenCalledWith(path, {
      headers: { 'Content-Type': 'application/json' },
      method,
      body: JSON.stringify(body),
    });
  });

  it('marks all notifications as read with an empty POST response', async () => {
    const fetchMock = stubFetch(emptyResponse());

    await expect(markAllNotificationsRead()).resolves.toBeUndefined();

    expect(fetchMock).toHaveBeenCalledWith('/api/notifications/read-all', {
      headers: { 'Content-Type': 'application/json' },
      method: 'POST',
    });
  });

  it('returns unread counts and preferences payloads', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(jsonResponse({ count: 7 }))
      .mockResolvedValueOnce(jsonResponse(prefs));
    vi.stubGlobal('fetch', fetchMock);

    await expect(getUnreadCount()).resolves.toBe(7);
    await expect(getNotificationPreferences()).resolves.toBe(prefs);

    expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/notifications/unread-count', {
      headers: { 'Content-Type': 'application/json' },
    });
    expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/notifications/preferences', {
      headers: { 'Content-Type': 'application/json' },
    });
  });

  it('updates notification preferences and returns the saved preferences', async () => {
    const saved = { ...prefs, enabled: false };
    const fetchMock = stubFetch(jsonResponse(saved));

    await expect(updateNotificationPreferences(prefs)).resolves.toBe(saved);

    expect(fetchMock).toHaveBeenCalledWith('/api/notifications/preferences', {
      headers: { 'Content-Type': 'application/json' },
      method: 'PUT',
      body: JSON.stringify(prefs),
    });
  });

  it('fetches notification metadata for the settings surfaces', async () => {
    const metadata = {
      categories: ['refresh', 'security', 'command', 'system'],
      digestWindows: ['30s', '2m', '5m', '15m'],
      severities: ['info', 'success', 'warning', 'error'],
    };
    const fetchMock = stubFetch(jsonResponse(metadata));

    await expect(getNotificationMetadata()).resolves.toBe(metadata);

    expect(fetchMock).toHaveBeenCalledWith('/api/notifications/metadata', {
      headers: { 'Content-Type': 'application/json' },
    });
  });

  it('throws the response body when a request fails', async () => {
    stubFetch(errorResponse(403, 'forbidden'));

    await expect(getUnreadCount()).rejects.toThrow('forbidden');
  });

  it('falls back to the status when an error body cannot be read', async () => {
    stubFetch(rejectingTextErrorResponse(503));

    await expect(listNotifications()).rejects.toThrow('Request failed: 503');
  });
});
