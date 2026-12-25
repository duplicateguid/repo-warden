import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { runWhileActive } from './animationLoop';

type MediaListener = () => void;

function stubReducedMotion(initial: boolean) {
  const listeners = new Set<MediaListener>();
  const query = {
    matches: initial,
    addEventListener: vi.fn((_event: string, cb: MediaListener) => listeners.add(cb)),
    removeEventListener: vi.fn((_event: string, cb: MediaListener) => listeners.delete(cb)),
  };
  Object.defineProperty(globalThis, 'matchMedia', { configurable: true, value: vi.fn(() => query) });
  return {
    query,
    set(matches: boolean) {
      query.matches = matches;
      for (const cb of listeners) cb();
    },
  };
}

function setHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
  document.dispatchEvent(new Event('visibilitychange'));
}

describe('runWhileActive', () => {
  let pending: Map<number, FrameRequestCallback>;
  let nextId: number;
  let cancel: ReturnType<typeof vi.fn<(id: number) => void>>;

  const flushFrame = (time: number) => {
    const entries = [...pending.entries()];
    pending.clear();
    for (const [, cb] of entries) cb(time);
  };

  beforeEach(() => {
    pending = new Map();
    nextId = 1;
    cancel = vi.fn<(id: number) => void>((id) => {
      pending.delete(id);
    });
    vi.spyOn(globalThis, 'requestAnimationFrame').mockImplementation((cb) => {
      pending.set(nextId, cb);
      return nextId++;
    });
    vi.spyOn(globalThis, 'cancelAnimationFrame').mockImplementation(cancel);
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
    stubReducedMotion(false);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    Reflect.deleteProperty(document, 'hidden');
  });

  it('keeps scheduling frames while the page is visible', () => {
    const onFrame = vi.fn();
    const dispose = runWhileActive(onFrame);

    flushFrame(10);
    flushFrame(20);

    expect(onFrame.mock.calls.map(([t]) => t)).toEqual([10, 20]);
    expect(pending.size).toBe(1);
    dispose();
  });

  it('cancels the pending frame when hidden and resumes when shown', () => {
    const onFrame = vi.fn();
    const dispose = runWhileActive(onFrame);
    flushFrame(10);

    setHidden(true);
    expect(cancel).toHaveBeenCalledTimes(1);
    expect(pending.size).toBe(0);
    flushFrame(20);
    expect(onFrame).toHaveBeenCalledTimes(1);

    setHidden(false);
    expect(pending.size).toBe(1);
    flushFrame(30);
    expect(onFrame).toHaveBeenCalledTimes(2);
    dispose();
  });

  it('does not double-schedule on repeated visible events', () => {
    const dispose = runWhileActive(vi.fn());

    setHidden(false);
    setHidden(false);

    expect(pending.size).toBe(1);
    dispose();
  });

  it('never starts when the page is already hidden', () => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: true });
    const dispose = runWhileActive(vi.fn());

    expect(globalThis.requestAnimationFrame).not.toHaveBeenCalled();
    dispose();
  });

  it('never starts under prefers-reduced-motion and follows live changes', () => {
    const media = stubReducedMotion(true);
    const onFrame = vi.fn();
    const dispose = runWhileActive(onFrame);
    expect(pending.size).toBe(0);

    media.set(false);
    expect(pending.size).toBe(1);
    flushFrame(10);
    expect(onFrame).toHaveBeenCalledTimes(1);

    media.set(true);
    expect(pending.size).toBe(0);
    dispose();
  });

  it('removes its listeners and cancels the frame on dispose', () => {
    const media = stubReducedMotion(false);
    const dispose = runWhileActive(vi.fn());

    dispose();

    expect(pending.size).toBe(0);
    expect(media.query.removeEventListener).toHaveBeenCalledTimes(1);
    setHidden(false);
    expect(pending.size).toBe(0);
  });

  it('tolerates hosts without matchMedia', () => {
    Object.defineProperty(globalThis, 'matchMedia', { configurable: true, value: undefined });
    const dispose = runWhileActive(vi.fn());

    expect(pending.size).toBe(1);
    dispose();
  });

  it('does not reschedule when a frame disposes the loop', () => {
    let dispose = () => {};
    dispose = runWhileActive(() => dispose());

    flushFrame(10);

    expect(pending.size).toBe(0);
  });
});
