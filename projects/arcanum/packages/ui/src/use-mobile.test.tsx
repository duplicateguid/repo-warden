import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { useIsMobile } from './use-mobile';

describe('useIsMobile', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function installMatchMedia(matches = false) {
    let changeListener: (() => void) | undefined;
    const mql = {
      matches,
      addEventListener: vi.fn((_event: string, listener: () => void) => {
        changeListener = listener;
      }),
      removeEventListener: vi.fn(),
    };
    vi.stubGlobal('matchMedia', vi.fn(() => mql));
    return { mql, fireChange: () => changeListener?.() };
  }

  it('reports true below 768px and false at or above it', () => {
    vi.stubGlobal('innerWidth', 767);
    installMatchMedia(true);
    const mobile = renderHook(() => useIsMobile());
    expect(mobile.result.current).toBe(true);
    mobile.unmount();

    vi.stubGlobal('innerWidth', 768);
    installMatchMedia(false);
    const desktop = renderHook(() => useIsMobile());
    expect(desktop.result.current).toBe(false);
    desktop.unmount();
  });

  it('updates from the media change listener and removes it on cleanup', () => {
    vi.stubGlobal('innerWidth', 1024);
    const { mql, fireChange } = installMatchMedia(false);
    const { result, unmount } = renderHook(() => useIsMobile());

    expect(result.current).toBe(false);
    act(() => {
      vi.stubGlobal('innerWidth', 500);
      fireChange();
    });
    expect(result.current).toBe(true);

    unmount();
    expect(mql.removeEventListener).toHaveBeenCalledWith('change', expect.any(Function));
  });
});
