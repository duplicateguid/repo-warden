import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';

import { useNotifications } from './useNotifications';
import { defaultNotificationPreferences } from '../lib/notification-types';
import { subscribeDeepLink } from '../lib/deepLinkNavigation';

const apiMock = vi.hoisted(() => ({
  listNotifications: vi.fn(),
  markNotificationsRead: vi.fn(),
  markAllNotificationsRead: vi.fn(),
  deleteNotifications: vi.fn(),
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
  emitNotificationMessage: vi.fn(),
  subscribeToNotificationMessages: vi.fn(() => () => undefined),
  getNotificationMetadata: vi.fn(),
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

const DESTINATION = '/repo/r1?tab=security';

interface MockPopup {
  onclick: (() => void) | null;
  close: ReturnType<typeof vi.fn>;
}

let popups: MockPopup[] = [];
let navigations: string[] = [];
let unsubscribe: (() => void) | undefined;

function stubNotificationApi() {
  const ctor = vi.fn(function mockNotification(this: MockPopup) {
    this.onclick = null;
    this.close = vi.fn();
    popups.push(this);
  });
  Object.defineProperty(ctor, 'permission', { configurable: true, value: 'granted' });
  vi.stubGlobal('Notification', ctor);
  return ctor;
}

function deliver(notification: Record<string, unknown>) {
  act(() => {
    MockWebSocket.instances[0].onmessage?.({
      data: JSON.stringify({ type: 'notification', push: true, inbox: true, data: notification }),
    } as MessageEvent);
  });
}

function linkedNotification(overrides: Record<string, unknown> = {}) {
  return {
    id: 'security-1',
    type: 'security.scan.complete',
    severity: 'warning',
    title: 'Security scan needs attention',
    detail: 'Review the scan results',
    timestamp: '2026-08-27T00:00:00.000Z',
    read: false,
    actionUrl: DESTINATION,
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal('WebSocket', MockWebSocket);
  MockWebSocket.instances = [];
  popups = [];
  navigations = [];
  unsubscribe = subscribeDeepLink((url) => navigations.push(url));
  apiMock.listNotifications.mockResolvedValue({ notifications: [], total: 0, unreadCount: 0 });
  apiMock.getNotificationPreferences.mockRejectedValue(new Error('not needed'));
  Object.defineProperty(document, 'hidden', { configurable: true, value: false });
});

afterEach(() => {
  unsubscribe?.();
});

function allowDesktop(update: (prefs: ReturnType<typeof defaultNotificationPreferences>) => void) {
  const prefs = defaultNotificationPreferences();
  act(() => {
    update({
      ...prefs,
      categories: {
        ...prefs.categories,
        security: { enabled: true, minSeverity: 'info', includeSuccess: true, desktop: true },
      },
      digest: { ...prefs.digest, enabled: false },
    });
  });
}

async function mountHook() {
  const rendered = renderHook(() => useNotifications());
  await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
  return rendered;
}

describe('a toast for a notification that names a destination', () => {
  it('offers to open it', async () => {
    const rendered = await mountHook();
    deliver(linkedNotification());

    expect(toastMock.warning).toHaveBeenCalledOnce();
    const options = toastMock.warning.mock.calls[0][1];
    expect(options.action).toEqual({ label: 'Open', onClick: expect.any(Function) });

    rendered.unmount();
  });

  it('navigates when that offer is taken', async () => {
    const rendered = await mountHook();
    deliver(linkedNotification());

    toastMock.warning.mock.calls[0][1].action.onClick();

    expect(navigations).toEqual([DESTINATION]);
    rendered.unmount();
  });

  it('offers nothing when there is no destination', async () => {
    const rendered = await mountHook();
    deliver(linkedNotification({ id: 'plain', actionUrl: undefined }));

    expect(toastMock.warning.mock.calls[0][1].action).toBeUndefined();
    rendered.unmount();
  });

  it('offers nothing for a destination that may not be followed', async () => {
    const rendered = await mountHook();
    deliver(linkedNotification({ id: 'external', actionUrl: 'https://example.com/settings' }));

    expect(toastMock.warning.mock.calls[0][1].action).toBeUndefined();
    rendered.unmount();
  });
});

describe('an OS popup for a notification that names a destination', () => {
  beforeEach(() => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: true });
  });

  it('navigates when clicked, and closes itself', async () => {
    const ctor = stubNotificationApi();
    const focus = vi.fn();
    vi.stubGlobal('focus', focus);

    const rendered = await mountHook();
    allowDesktop(rendered.result.current.updatePreferences);
    deliver(linkedNotification());

    expect(ctor).toHaveBeenCalledOnce();
    expect(popups).toHaveLength(1);
    popups[0].onclick?.();

    expect(focus).toHaveBeenCalled();
    expect(navigations).toEqual([DESTINATION]);
    expect(popups[0].close).toHaveBeenCalled();

    rendered.unmount();
  });

  it('leaves a destination-less popup with no click handler', async () => {
    stubNotificationApi();
    const rendered = await mountHook();
    allowDesktop(rendered.result.current.updatePreferences);
    deliver(linkedNotification({ id: 'plain', actionUrl: undefined }));

    expect(popups).toHaveLength(1);
    expect(popups[0].onclick).toBeNull();

    rendered.unmount();
  });
});
