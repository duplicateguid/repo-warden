import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useNotifications } from './useNotifications';

/**
 * Between-saves push suppression.
 *
 * When a user mutes something, envelopes already in flight still carry the
 * server's PRE-toggle decision — `push: true` for a notification the user has
 * just silenced. The client's local preference check is what vetoes those, and
 * the composition is deliberately conservative: the server's decision AND the
 * local one, so whichever side is newer can suppress.
 *
 *   server newer (muted in another tab)  -> the server's flag vetoes
 *   client newer (just toggled, save in flight) -> the local check vetoes
 *
 * Only both-yes delivers. Dropping either conjunct keeps one direction and
 * silently loses the other.
 *
 * This behaviour was never broken, but it had no test of its own — it was
 * implied by `shouldShowToast` calling `shouldDeliver`, and an audit of the
 * ADR 011 reconciliation reported it as lost because the mirror it used to be
 * spelled with had gone. It was not lost; it was merely unpinned, and an
 * unpinned behaviour is one refactor from being lost for real. Hence this.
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

const MUTED_TYPE = 'security.scan.failed';

function prefsMuting(type: string) {
  return {
    schemaVersion: 2,
    enabled: true,
    mutedTypes: [type],
    categories: {
      security: { enabled: true, minSeverity: 'info', includeSuccess: true, desktop: false },
    },
    digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
    desktopWhenHidden: true,
    collapseRepeats: false,
  };
}

function staleEnvelope() {
  return JSON.stringify({
    type: 'notification',
    // The server had not seen the mute when it decided.
    push: true,
    inbox: true,
    data: {
      id: 'stale-1',
      type: MUTED_TYPE,
      severity: 'warning',
      title: 'decided before the save landed',
      timestamp: '2026-08-27T00:00:00.000Z',
      read: false,
    },
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal('WebSocket', MockWebSocket);
  MockWebSocket.instances = [];
  apiMock.listNotifications.mockResolvedValue({ notifications: [], total: 0, unreadCount: 0 });
});

describe('a stale push decision is vetoed by newer local preferences', () => {
  it('raises no toast for a type the user has just muted', async () => {
    apiMock.getNotificationPreferences.mockResolvedValue(prefsMuting(MUTED_TYPE));
    const rendered = renderHook(() => useNotifications());
    await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
    await waitFor(() => {
      expect(rendered.result.current.preferences?.mutedTypes).toContain(MUTED_TYPE);
    });

    act(() => {
      MockWebSocket.instances[0].onmessage?.({ data: staleEnvelope() } as MessageEvent);
    });

    expect(toastMock.warning).not.toHaveBeenCalled();
    expect(toastMock.info).not.toHaveBeenCalled();
    expect(toastMock.error).not.toHaveBeenCalled();

    rendered.unmount();
  });

  it('keeps it out of the panel too', async () => {
    apiMock.getNotificationPreferences.mockResolvedValue(prefsMuting(MUTED_TYPE));
    const rendered = renderHook(() => useNotifications());
    await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
    await waitFor(() => {
      expect(rendered.result.current.preferences?.mutedTypes).toContain(MUTED_TYPE);
    });

    act(() => {
      MockWebSocket.instances[0].onmessage?.({ data: staleEnvelope() } as MessageEvent);
    });

    expect(rendered.result.current.notifications).toEqual([]);

    rendered.unmount();
  });

  it('still delivers once the local preferences agree, so the veto is not unconditional', async () => {
    // The liveness half: without this, a client that suppressed everything
    // would satisfy both assertions above and look perfectly healthy.
    apiMock.getNotificationPreferences.mockResolvedValue(prefsMuting('some.other.type'));
    const rendered = renderHook(() => useNotifications());
    await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
    await waitFor(() => {
      expect(rendered.result.current.preferences?.mutedTypes).toContain('some.other.type');
    });

    act(() => {
      MockWebSocket.instances[0].onmessage?.({ data: staleEnvelope() } as MessageEvent);
    });

    expect(rendered.result.current.notifications.map(n => n.id)).toEqual(['stale-1']);
    expect(toastMock.warning).toHaveBeenCalled();

    rendered.unmount();
  });

  /**
   * The inbox counterpart, asserting a DIFFERENT property on purpose.
   *
   * Push is `server AND local`. Inbox is server-wins outright — not a second
   * opinion — because the server knows about mutes made in another tab and a
   * client re-deciding from a stale copy would silently empty the bell.
   *
   * Symmetrising these two tests would re-import into the suite the very
   * asymmetry bug the production code avoids, and it would pass, because both
   * directions agree whenever the two copies happen to match.
   */
  it('lets a present inbox:false win over permissive local preferences', async () => {
    // Local preferences would happily list this; the server says no, because it
    // knows about a mute this client has not seen yet.
    apiMock.getNotificationPreferences.mockResolvedValue(prefsMuting('some.other.type'));
    const rendered = renderHook(() => useNotifications());
    await waitFor(() => expect(rendered.result.current.isLoading).toBe(false));
    await waitFor(() => {
      expect(rendered.result.current.preferences?.mutedTypes).toContain('some.other.type');
    });

    act(() => {
      MockWebSocket.instances[0].onmessage?.({
        data: JSON.stringify({
          type: 'notification',
          push: false,
          inbox: false,
          data: {
            id: 'server-says-no', type: MUTED_TYPE, severity: 'warning',
            title: 'muted in another tab', timestamp: '2026-08-27T00:00:00.000Z', read: false,
          },
        }),
      } as MessageEvent);
    });

    expect(rendered.result.current.notifications).toEqual([]);

    rendered.unmount();
  });
});
