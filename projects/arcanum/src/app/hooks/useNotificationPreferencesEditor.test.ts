import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { NotificationPreferences } from '../lib/notification-types';
import { defaultNotificationPreferences } from '../lib/notification-types';
import {
  resetNotificationPreferencesEditorState,
  useNotificationPreferencesEditor,
} from './useNotificationPreferencesEditor';

const apiMock = vi.hoisted(() => ({
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({ error: vi.fn() }));
const syncMock = vi.hoisted(() => vi.fn());

vi.mock('../api/notifications', () => apiMock);
vi.mock('sonner', () => ({ toast: toastMock }));
vi.mock('../context/NotificationContext', () => ({
  useNotificationContext: () => ({ updatePreferences: syncMock }),
}));

const SAVE_FAILED_MESSAGE = 'Failed to save notification preferences';

interface Deferred<T> {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason?: unknown) => void;
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

/** Let every already-settled microtask link in the save chain run. */
async function flush(): Promise<void> {
  await act(async () => {
    for (let i = 0; i < 20; i++) await Promise.resolve();
  });
}

function prefsWith(overrides: Partial<NotificationPreferences>): NotificationPreferences {
  return { ...defaultNotificationPreferences(), ...overrides };
}

const loaded = prefsWith({ collapseRepeats: true });
const editA = prefsWith({ enabled: false });
const editB = prefsWith({ desktopWhenHidden: false });
const serverA = prefsWith({ enabled: false, mutedTypes: ['from-server-a'] });
const serverB = prefsWith({ desktopWhenHidden: false, mutedTypes: ['from-server-b'] });

async function renderLoadedEditor() {
  const rendered = renderHook(() => useNotificationPreferencesEditor());
  await waitFor(() => expect(rendered.result.current.loading).toBe(false));
  return rendered;
}

beforeEach(() => {
  vi.clearAllMocks();
  resetNotificationPreferencesEditorState();
  apiMock.getNotificationPreferences.mockResolvedValue(loaded);
  apiMock.updateNotificationPreferences.mockResolvedValue(loaded);
});

describe('useNotificationPreferencesEditor', () => {
  it.each([
    ['resolves', () => apiMock.getNotificationPreferences.mockResolvedValue(loaded), loaded, false],
    ['rejects', () => apiMock.getNotificationPreferences.mockRejectedValue(new Error('boom')), null, true],
  ] as const)('loads preferences when the fetch %s', async (_name, arrange, expectedPrefs, expectedError) => {
    arrange();
    const rendered = await renderLoadedEditor();

    expect(rendered.result.current.prefs).toEqual(expectedPrefs);
    expect(rendered.result.current.error).toBe(expectedError);
  });

  it('syncs a successful mount-time read into the live notification context', async () => {
    // Reproduces the reviewer's scenario: the provider's own mount-time read
    // (in useNotifications) failed and left its `loadedPrefs` null, but this
    // editor's later read succeeds. The editor must forward that snapshot to
    // the context via `sync`/`updatePreferences`, not just its own state,
    // otherwise live toast/panel filtering keeps failing open even though the
    // Settings screen shows the real preferences.
    await renderLoadedEditor();

    expect(syncMock).toHaveBeenCalledWith(loaded);
  });

  it('does not sync into context when the mount-time read fails', async () => {
    apiMock.getNotificationPreferences.mockRejectedValue(new Error('boom'));
    await renderLoadedEditor();

    expect(syncMock).not.toHaveBeenCalled();
  });

  it('applies a save optimistically and reconciles with the server copy', async () => {
    apiMock.updateNotificationPreferences.mockResolvedValue(serverA);
    const rendered = await renderLoadedEditor();

    act(() => { rendered.result.current.save(editA); });
    expect(rendered.result.current.prefs).toEqual(editA);
    expect(syncMock).toHaveBeenCalledWith(editA);

    await flush();
    expect(rendered.result.current.prefs).toEqual(serverA);
    expect(syncMock).toHaveBeenLastCalledWith(serverA);
  });

  it('serialises rapid saves and ignores a superseded response', async () => {
    const first = deferred<NotificationPreferences>();
    const second = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    const rendered = await renderLoadedEditor();

    act(() => {
      rendered.result.current.save(editA);
      rendered.result.current.save(editB);
    });
    await flush();

    // The second write waits for the first, so the server cannot apply them out
    // of order.
    expect(apiMock.updateNotificationPreferences).toHaveBeenCalledTimes(1);
    expect(apiMock.updateNotificationPreferences).toHaveBeenCalledWith(editA);
    expect(rendered.result.current.prefs).toEqual(editB);

    first.resolve(serverA);
    await flush();

    // The stale response must not clobber the newer edit.
    expect(rendered.result.current.prefs).toEqual(editB);
    expect(syncMock).not.toHaveBeenCalledWith(serverA);
    expect(apiMock.updateNotificationPreferences).toHaveBeenCalledTimes(2);
    expect(apiMock.updateNotificationPreferences).toHaveBeenLastCalledWith(editB);

    second.resolve(serverB);
    await flush();
    expect(rendered.result.current.prefs).toEqual(serverB);
    expect(syncMock).toHaveBeenLastCalledWith(serverB);
  });

  it('reports a failed save and stays silent for a superseded failure', async () => {
    const first = deferred<NotificationPreferences>();
    const second = deferred<NotificationPreferences>();
    apiMock.updateNotificationPreferences
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    const rendered = await renderLoadedEditor();

    act(() => {
      rendered.result.current.save(editA);
      rendered.result.current.save(editB);
    });
    await flush();

    first.reject(new Error('stale save failed'));
    await flush();
    expect(toastMock.error).not.toHaveBeenCalled();

    second.reject(new Error('save failed'));
    await flush();
    expect(toastMock.error).toHaveBeenCalledExactlyOnceWith(SAVE_FAILED_MESSAGE);
    expect(rendered.result.current.prefs).toEqual(editB);
  });

  // The two editors live in different settings tabs, which Radix unmounts, so
  // a tab switch can replace the editor while its PUT is still in flight.
  // Ordering has to hold across that remount, not just within one mount.
  describe('across an editor remount', () => {
    it('serialises the next editor writes behind the pending one', async () => {
      const first = deferred<NotificationPreferences>();
      const second = deferred<NotificationPreferences>();
      apiMock.updateNotificationPreferences
        .mockReturnValueOnce(first.promise)
        .mockReturnValueOnce(second.promise);

      const firstEditor = await renderLoadedEditor();
      act(() => { firstEditor.result.current.save(editA); });
      await flush();
      firstEditor.unmount();

      const secondEditor = renderHook(() => useNotificationPreferencesEditor());
      act(() => { secondEditor.result.current.save(editB); });
      await flush();

      // The second editor must not race the write the first one left behind.
      expect(apiMock.updateNotificationPreferences).toHaveBeenCalledTimes(1);
      expect(apiMock.updateNotificationPreferences).toHaveBeenCalledWith(editA);

      first.resolve(serverA);
      await flush();
      expect(apiMock.updateNotificationPreferences).toHaveBeenCalledTimes(2);
      expect(apiMock.updateNotificationPreferences).toHaveBeenLastCalledWith(editB);
      // The stale response belongs to a superseded save and must not land.
      expect(secondEditor.result.current.prefs).toEqual(editB);

      second.resolve(serverB);
      await flush();
      expect(secondEditor.result.current.prefs).toEqual(serverB);
    });

    it('drops a queued read that a newer save has already superseded', async () => {
      const first = deferred<NotificationPreferences>();
      const pendingForever = deferred<NotificationPreferences>();
      apiMock.updateNotificationPreferences
        .mockReturnValueOnce(first.promise)
        // Left unresolved so only the queued read could change state here.
        .mockReturnValueOnce(pendingForever.promise);

      const firstEditor = await renderLoadedEditor();
      act(() => { firstEditor.result.current.save(editA); });
      await flush();
      firstEditor.unmount();

      // This editor reads while the previous PUT is unresolved, so the server
      // snapshot it gets back predates that write.
      const secondEditor = renderHook(() => useNotificationPreferencesEditor());
      act(() => { secondEditor.result.current.save(editB); });
      await flush();

      first.resolve(serverA);
      await flush();

      expect(secondEditor.result.current.prefs).toEqual(editB);
      expect(secondEditor.result.current.prefs).not.toEqual(loaded);
    });
  });
});
