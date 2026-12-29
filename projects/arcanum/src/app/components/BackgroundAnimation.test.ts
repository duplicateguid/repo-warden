import { act, cleanup, render } from '@testing-library/react';
import { createElement } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { canvasContextMock } from './background/canvasFixture';
import { BackgroundAnimation } from './BackgroundAnimation';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('BackgroundAnimation render loop', () => {
  let rafCallbacks: FrameRequestCallback[];

  beforeEach(() => {
    rafCallbacks = [];
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(canvasContextMock());
    vi.spyOn(globalThis, 'requestAnimationFrame').mockImplementation((callback) => {
      rafCallbacks.push(callback);
      return rafCallbacks.length;
    });
    vi.spyOn(globalThis, 'cancelAnimationFrame').mockImplementation(() => undefined);
    Object.defineProperty(globalThis, 'innerWidth', { configurable: true, value: 800 });
    Object.defineProperty(globalThis, 'innerHeight', { configurable: true, value: 600 });
    Object.defineProperty(globalThis, 'devicePixelRatio', { configurable: true, value: 1 });
    Object.defineProperty(globalThis, 'matchMedia', {
      configurable: true,
      value: vi.fn(() => ({ matches: false })),
    });
  });

  it('initializes canvas animation state and renders a frame', () => {
    render(
      createElement(BackgroundAnimation, {
        plugins: [
          { name: 'Docs', type: 'rune', shortDescription: 'Documentation helper' },
          { name: 'Security', type: 'aspect', shortDescription: 'Security helper' },
        ] as never,
      }),
    );

    act(() => {
      rafCallbacks.shift()?.(50);
      for (let frame = 1; frame <= 700; frame++) {
        rafCallbacks.shift()?.(50 + frame * 50);
      }
    });

    const ctx = vi.mocked(HTMLCanvasElement.prototype.getContext).mock.results[0].value as CanvasRenderingContext2D;
    expect(ctx.clearRect).toHaveBeenCalled();
    expect(ctx.beginPath).toHaveBeenCalled();
    expect(globalThis.requestAnimationFrame).toHaveBeenCalled();
    // Drives 700 synchronous frames through a jsdom canvas mock: ~1.5s on a
    // developer machine, but this is the single slowest test in the suite and
    // it degrades with worker contention, not with anything it asserts. A
    // loaded CI runner has been observed at 17s, which overran the previous
    // 15s deadline and failed the build on timing alone. The budget is
    // therefore set well clear of the worst observed run rather than just
    // above it; a real regression here fails on the assertions, not the clock.
  }, 60000);

  it('stops scheduling frames while the tab is hidden and resumes when shown', () => {
    const { unmount } = render(createElement(BackgroundAnimation));
    const rafMock = vi.mocked(globalThis.requestAnimationFrame);
    const cancelMock = vi.mocked(globalThis.cancelAnimationFrame);
    const setHidden = (hidden: boolean) => {
      Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
      document.dispatchEvent(new Event('visibilitychange'));
    };

    try {
      const scheduledBeforeHide = rafMock.mock.calls.length;
      expect(scheduledBeforeHide).toBe(1);

      setHidden(true);
      expect(cancelMock).toHaveBeenCalledTimes(1);

      setHidden(false);
      expect(rafMock).toHaveBeenCalledTimes(scheduledBeforeHide + 1);
    } finally {
      Reflect.deleteProperty(document, 'hidden');
      unmount();
    }
  });

  it('does not animate when reduced motion is requested', () => {
    Object.defineProperty(globalThis, 'matchMedia', {
      configurable: true,
      value: vi.fn(() => ({ matches: true })),
    });

    render(createElement(BackgroundAnimation));

    expect(globalThis.requestAnimationFrame).not.toHaveBeenCalled();
  });
});
