import '@testing-library/jest-dom/vitest';
import { afterEach } from 'vitest';

class ResizeObserverStub {
  observe(): void { /* intentionally empty: ResizeObserver mock */ }
  unobserve(): void { /* intentionally empty: ResizeObserver mock */ }
  disconnect(): void { /* intentionally empty: ResizeObserver mock */ }
}

globalThis.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver;

// Files marked `@vitest-environment node` have no DOM, so nothing to clean up
// and no reason to load the testing library.
if (typeof document !== 'undefined') {
  const { cleanup } = await import('@testing-library/react');
  afterEach(() => {
    cleanup();
  });
}

// jsdom lacks the pointer-capture + scrollIntoView APIs that Radix primitives
// (dropdown menus, selects) rely on to open. Stub them so menu interactions work.
if (typeof Element !== 'undefined') {
  const proto = Element.prototype as unknown as Record<string, unknown>;
  proto.hasPointerCapture ??= () => false;
  proto.setPointerCapture ??= () => {};
  proto.releasePointerCapture ??= () => {};
  proto.scrollIntoView ??= () => {};
}
