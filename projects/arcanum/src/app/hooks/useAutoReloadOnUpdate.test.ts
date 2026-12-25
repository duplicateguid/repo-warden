import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  AUTO_RELOAD_CHANGED_EVENT,
  AUTO_RELOAD_STORAGE_KEY,
  isAutoReloadEnabled,
  setAutoReloadEnabled,
  useAutoReloadOnUpdate,
} from './useAutoReloadOnUpdate';

type ToastData = {
  description?: string;
  duration?: number;
  action?: { label: string; onClick: () => void };
};

const toastMock = vi.hoisted(() => ({
  info: vi.fn((_message: string, _data?: ToastData) => 'toast-id'),
  dismiss: vi.fn(),
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

const store = new Map<string, string>();
const localStorageStub = {
  getItem: vi.fn((key: string) => (store.has(key) ? store.get(key)! : null)),
  setItem: vi.fn((key: string, value: string) => { store.set(key, String(value)); }),
  removeItem: vi.fn((key: string) => { store.delete(key); }),
  clear: vi.fn(() => { store.clear(); }),
};

function setDocumentHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
}

function renderAutoReload(overrides: Partial<Parameters<typeof useAutoReloadOnUpdate>[0]> = {}) {
  const reload = vi.fn();
  const rendered = renderHook(
    (props: Parameters<typeof useAutoReloadOnUpdate>[0]) => useAutoReloadOnUpdate(props),
    { initialProps: { isStale: true, busy: false, countdownMs: 100, reload, ...overrides } },
  );
  return { ...rendered, reload };
}

describe('auto-reload preference helpers', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    store.clear();
    Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: localStorageStub });
  });

  it.each([
    [null, true],
    ['true', true],
    ['false', false],
  ] as const)('reads %s from localStorage as %s', (stored, expected) => {
    if (stored !== null) store.set(AUTO_RELOAD_STORAGE_KEY, stored);

    expect(isAutoReloadEnabled()).toBe(expected);
  });

  it('defaults to enabled when localStorage cannot be read', () => {
    localStorageStub.getItem.mockImplementationOnce(() => { throw new Error('denied'); });

    expect(isAutoReloadEnabled()).toBe(true);
  });

  it('persists changes and dispatches the preference event', () => {
    const listener = vi.fn();
    globalThis.addEventListener(AUTO_RELOAD_CHANGED_EVENT, listener);

    setAutoReloadEnabled(false);

    expect(localStorageStub.setItem).toHaveBeenCalledWith(AUTO_RELOAD_STORAGE_KEY, 'false');
    expect(listener).toHaveBeenCalledTimes(1);
    expect((listener.mock.calls[0][0] as CustomEvent<boolean>).detail).toBe(false);
    globalThis.removeEventListener(AUTO_RELOAD_CHANGED_EVENT, listener);
  });

  it('still dispatches when localStorage cannot be written', () => {
    const listener = vi.fn();
    localStorageStub.setItem.mockImplementationOnce(() => { throw new Error('denied'); });
    globalThis.addEventListener(AUTO_RELOAD_CHANGED_EVENT, listener);

    setAutoReloadEnabled(true);

    expect(listener).toHaveBeenCalledTimes(1);
    globalThis.removeEventListener(AUTO_RELOAD_CHANGED_EVENT, listener);
  });
});

describe('useAutoReloadOnUpdate', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    store.clear();
    Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: localStorageStub });
    setDocumentHidden(false);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('shows a cancellable toast and reloads after the countdown', () => {
    const { reload, unmount } = renderAutoReload();

    expect(toastMock.info).toHaveBeenCalledWith('Update ready', expect.objectContaining({
      description: 'Reloading shortly to apply the new version.',
      duration: 100,
      action: expect.objectContaining({ label: 'Not now' }),
    }));
    act(() => { vi.advanceTimersByTime(100); });

    expect(reload).toHaveBeenCalledTimes(1);
    unmount();
    expect(toastMock.dismiss).toHaveBeenCalledWith('toast-id');
  });

  it('cancels a pending reload from the toast action until staleness resets', () => {
    const { reload, rerender } = renderAutoReload();
    const action = toastMock.info.mock.calls[0]?.[1]?.action;
    if (!action) throw new Error('expected the update toast to offer a "Not now" action');

    act(() => { action.onClick(); });
    act(() => { vi.advanceTimersByTime(100); });

    expect(reload).not.toHaveBeenCalled();
    expect(toastMock.dismiss).toHaveBeenCalledWith('toast-id');

    rerender({ isStale: false, busy: false, countdownMs: 100, reload });
    rerender({ isStale: true, busy: false, countdownMs: 100, reload });
    act(() => { vi.advanceTimersByTime(100); });

    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('reloads immediately when the document is hidden', () => {
    setDocumentHidden(true);

    const { reload } = renderAutoReload();

    expect(reload).toHaveBeenCalledTimes(1);
    expect(toastMock.info).not.toHaveBeenCalled();
  });

  it('does not schedule reloads while disabled, not stale, or busy', () => {
    store.set(AUTO_RELOAD_STORAGE_KEY, 'false');
    const { reload, rerender } = renderAutoReload();

    rerender({ isStale: false, busy: false, countdownMs: 100, reload });
    rerender({ isStale: true, busy: true, countdownMs: 100, reload });
    act(() => { vi.advanceTimersByTime(300); });

    expect(toastMock.info).not.toHaveBeenCalled();
    expect(reload).not.toHaveBeenCalled();
  });

  describe('forceReload (config changed by the update)', () => {
    it.each([
      ['opted out of auto-reload', { forceReload: true }, 'false'],
      ['opted in', { forceReload: true }, 'true'],
    ] as const)('reloads at once without a countdown when %s', (_name, overrides, pref) => {
      store.set(AUTO_RELOAD_STORAGE_KEY, pref);

      const { reload } = renderAutoReload(overrides);

      expect(reload).toHaveBeenCalledTimes(1);
      expect(toastMock.info).not.toHaveBeenCalled();
    });

    it('does not bypass the opt-out when the signal is not set', () => {
      store.set(AUTO_RELOAD_STORAGE_KEY, 'false');

      const { reload } = renderAutoReload({ forceReload: false });
      act(() => { vi.advanceTimersByTime(1000); });

      expect(reload).not.toHaveBeenCalled();
    });

    it('does not reload when the build is current, even if the signal is set', () => {
      const { reload } = renderAutoReload({ forceReload: true, isStale: false });

      expect(reload).not.toHaveBeenCalled();
    });

    it('still defers while busy and reloads once the app is idle', () => {
      store.set(AUTO_RELOAD_STORAGE_KEY, 'false');
      const { reload, rerender } = renderAutoReload({ forceReload: true, busy: true });

      expect(reload).not.toHaveBeenCalled();
      rerender({ isStale: true, busy: false, forceReload: true, countdownMs: 100, reload });

      expect(reload).toHaveBeenCalledTimes(1);
    });
  });

  it('clears a pending toast and timer when work becomes busy', () => {
    const { reload, rerender } = renderAutoReload();

    rerender({ isStale: true, busy: true, countdownMs: 100, reload });
    act(() => { vi.advanceTimersByTime(100); });

    expect(toastMock.dismiss).toHaveBeenCalledWith('toast-id');
    expect(reload).not.toHaveBeenCalled();
  });

  it('reacts to preference and storage events and removes listeners on unmount', () => {
    const addListener = vi.spyOn(globalThis, 'addEventListener');
    const removeListener = vi.spyOn(globalThis, 'removeEventListener');
    const { reload, unmount } = renderAutoReload();

    act(() => { setAutoReloadEnabled(false); });
    act(() => { vi.advanceTimersByTime(100); });

    expect(reload).not.toHaveBeenCalled();
    expect(toastMock.dismiss).toHaveBeenCalledWith('toast-id');

    store.set(AUTO_RELOAD_STORAGE_KEY, 'true');
    act(() => { globalThis.dispatchEvent(new StorageEvent('storage')); });
    act(() => { vi.advanceTimersByTime(100); });

    expect(reload).toHaveBeenCalledTimes(1);
    unmount();
    expect(addListener).toHaveBeenCalledWith(AUTO_RELOAD_CHANGED_EVENT, expect.any(Function));
    expect(addListener).toHaveBeenCalledWith('storage', expect.any(Function));
    expect(removeListener).toHaveBeenCalledWith(AUTO_RELOAD_CHANGED_EVENT, expect.any(Function));
    expect(removeListener).toHaveBeenCalledWith('storage', expect.any(Function));
  });
});
