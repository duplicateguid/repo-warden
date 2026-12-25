import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { documentVisible, useVisibleInterval } from './useVisibleInterval';

const EVERY_MS = 1_000;

describe('useVisibleInterval', () => {
  let visibility: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    vi.useFakeTimers();
    visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible');
  });

  afterEach(() => {
    visibility.mockRestore();
    vi.useRealTimers();
  });

  it('ticks on the interval while visible', () => {
    const tick = vi.fn();
    renderHook(() => useVisibleInterval(tick, EVERY_MS));

    vi.advanceTimersByTime(EVERY_MS * 3);

    expect(tick).toHaveBeenCalledTimes(3);
  });

  it('skips ticks while hidden and ticks once when shown again', () => {
    const tick = vi.fn();
    renderHook(() => useVisibleInterval(tick, EVERY_MS));

    visibility.mockReturnValue('hidden');
    vi.advanceTimersByTime(EVERY_MS * 5);
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(tick).not.toHaveBeenCalled();

    visibility.mockReturnValue('visible');
    act(() => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(tick).toHaveBeenCalledTimes(1);
  });

  it('ticks on window focus while visible', () => {
    const tick = vi.fn();
    renderHook(() => useVisibleInterval(tick, EVERY_MS));

    act(() => {
      globalThis.dispatchEvent(new Event('focus'));
    });

    expect(tick).toHaveBeenCalledTimes(1);
  });

  it.each([
    { name: 'disabled', everyMs: EVERY_MS, enabled: false },
    { name: 'a non-positive cadence', everyMs: 0, enabled: true },
  ])('never ticks when $name', ({ everyMs, enabled }) => {
    const tick = vi.fn();
    renderHook(() => useVisibleInterval(tick, everyMs, enabled));

    vi.advanceTimersByTime(EVERY_MS * 3);
    act(() => {
      globalThis.dispatchEvent(new Event('focus'));
    });

    expect(tick).not.toHaveBeenCalled();
  });

  it('removes its listeners and timer on unmount', () => {
    const tick = vi.fn();
    const { unmount } = renderHook(() => useVisibleInterval(tick, EVERY_MS));
    unmount();

    vi.advanceTimersByTime(EVERY_MS * 3);
    globalThis.dispatchEvent(new Event('focus'));
    document.dispatchEvent(new Event('visibilitychange'));

    expect(tick).not.toHaveBeenCalled();
  });

  it.each([
    { state: 'visible', expected: true },
    { state: 'prerender', expected: true },
    { state: 'hidden', expected: false },
  ] as const)('documentVisible is $expected for $state', ({ state, expected }) => {
    visibility.mockReturnValue(state);

    expect(documentVisible()).toBe(expected);
  });
});
