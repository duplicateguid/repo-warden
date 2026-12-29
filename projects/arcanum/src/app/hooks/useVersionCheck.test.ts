import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useVersionCheck } from './useVersionCheck';

const apiMock = vi.hoisted(() => ({
  getVersion: vi.fn(),
}));

const notificationsMock = vi.hoisted(() => ({
  subscribeToNotificationMessages: vi.fn(),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('../api/notifications', () => ({
  subscribeToNotificationMessages: notificationsMock.subscribeToNotificationMessages,
}));

interface WindowWithBuildVersion extends Window {
  __ARCANUM_BUILD_VERSION__?: string;
}

const capabilities = {
  os: 'linux',
  service_management: true,
  in_app_update: true,
  bare_url: true,
  zellij_reaper: true,
};

type NotificationListener = (message: { type: string; data: unknown }) => void;

function setMetaVersion(version: string) {
  const meta = document.createElement('meta');
  meta.name = 'arc-build-version';
  meta.content = version;
  document.head.append(meta);
}

function setGlobalVersion(version: string | undefined) {
  (globalThis as unknown as WindowWithBuildVersion).__ARCANUM_BUILD_VERSION__ = version;
}

function renderVersionCheck() {
  return renderHook(() => useVersionCheck());
}

describe('useVersionCheck', () => {
  let listener: NotificationListener | undefined;
  let unsubscribe: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    vi.clearAllMocks();
    vi.useRealTimers();
    document.head.innerHTML = '';
    setGlobalVersion(undefined);
    listener = undefined;
    unsubscribe = vi.fn();
    notificationsMock.subscribeToNotificationMessages.mockImplementation((next: NotificationListener) => {
      listener = next;
      return unsubscribe;
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    document.head.innerHTML = '';
    setGlobalVersion(undefined);
  });

  it('normalizes meta and server versions and marks the build stale when they differ', async () => {
    setMetaVersion(' v1.2.3 ');
    apiMock.getVersion.mockResolvedValue({ version: 'v1.2.4', capabilities });

    const { result } = renderVersionCheck();

    expect(result.current).toEqual({ buildVersion: '1.2.3', serverVersion: '1.2.3', isStale: false });
    await waitFor(() => expect(result.current).toEqual({ buildVersion: '1.2.3', serverVersion: '1.2.4', isStale: true }));
  });

  it('uses the global embedded version when no meta tag exists and stays up to date', async () => {
    setGlobalVersion('v2.0.0');
    apiMock.getVersion.mockResolvedValue({ version: ' 2.0.0 ', capabilities });

    const { result } = renderVersionCheck();

    await waitFor(() => expect(result.current).toEqual({ buildVersion: '2.0.0', serverVersion: '2.0.0', isStale: false }));
  });

  it('adopts the first non-empty server version when no embedded version exists', async () => {
    apiMock.getVersion.mockResolvedValue({ version: 'v3.1.0', capabilities });

    const { result } = renderVersionCheck();

    expect(result.current).toEqual({ buildVersion: '', serverVersion: null, isStale: false });
    await waitFor(() => expect(result.current).toEqual({ buildVersion: '3.1.0', serverVersion: '3.1.0', isStale: false }));
  });

  it.each([
    ['empty version response', { version: '   ', capabilities }],
    ['failed request', new Error('offline')],
  ] as const)('leaves state unchanged after an %s', async (_name, response) => {
    setMetaVersion('v4.0.0');
    if (response instanceof Error) {
      apiMock.getVersion.mockRejectedValue(response);
    } else {
      apiMock.getVersion.mockResolvedValue(response);
    }

    const { result } = renderVersionCheck();

    await waitFor(() => expect(apiMock.getVersion).toHaveBeenCalledTimes(1));
    expect(result.current).toEqual({ buildVersion: '4.0.0', serverVersion: '4.0.0', isStale: false });
  });

  it('polls for version changes on an interval', async () => {
    vi.useFakeTimers();
    setMetaVersion('v5.0.0');
    apiMock.getVersion
      .mockResolvedValueOnce({ version: '5.0.0', capabilities })
      .mockResolvedValueOnce({ version: '5.0.1', capabilities });

    const { result } = renderVersionCheck();
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(1);

    await act(async () => {
      vi.advanceTimersByTime(60_000);
      await Promise.resolve();
      await Promise.resolve();
    });

    expect(result.current).toMatchObject({ serverVersion: '5.0.1', isStale: true });
  });

  it('skips polls while the tab is hidden and checks once when it is shown again', async () => {
    vi.useFakeTimers();
    setMetaVersion('v5.0.0');
    apiMock.getVersion.mockResolvedValue({ version: '5.0.0', capabilities });
    renderVersionCheck();
    await act(async () => {
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(1);

    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    await act(async () => {
      vi.advanceTimersByTime(180_000);
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(1);

    visibility.mockReturnValue('visible');
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(2);
    visibility.mockRestore();
  });

  it('checks immediately for system update notifications only', async () => {
    setMetaVersion('v6.0.0');
    apiMock.getVersion
      .mockResolvedValueOnce({ version: '6.0.0', capabilities })
      .mockResolvedValueOnce({ version: '6.0.1', capabilities });

    const { result } = renderVersionCheck();
    await waitFor(() => expect(apiMock.getVersion).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(listener).toBeDefined());

    await act(async () => {
      listener?.({ type: 'notification', data: { type: 'other' } });
      listener?.({ type: 'event', data: { type: 'system.update' } });
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(1);

    await act(async () => {
      listener?.({ type: 'notification', data: { type: 'system.update' } });
      await Promise.resolve();
      await Promise.resolve();
    });

    await waitFor(() => expect(apiMock.getVersion).toHaveBeenCalledTimes(2));
    expect(result.current).toMatchObject({ serverVersion: '6.0.1', isStale: true });
  });

  it('clears polling and notification subscriptions on unmount', async () => {
    vi.useFakeTimers();
    const clearIntervalSpy = vi.spyOn(globalThis, 'clearInterval');
    setMetaVersion('v7.0.0');
    apiMock.getVersion.mockResolvedValue({ version: '7.0.0', capabilities });

    const { unmount } = renderVersionCheck();
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(apiMock.getVersion).toHaveBeenCalledTimes(1);

    unmount();

    expect(clearIntervalSpy).toHaveBeenCalledTimes(1);
    expect(unsubscribe).toHaveBeenCalledTimes(1);
  });
});
