import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { installChunkReload } from './chunkReload';

const KEY = 'arcanum-chunk-reload-at';

describe('installChunkReload', () => {
  const reload = vi.fn();
  let dispose: () => void;

  beforeEach(() => {
    reload.mockReset();
    sessionStorage.clear();
    Object.defineProperty(globalThis, 'location', {
      configurable: true,
      value: { ...globalThis.location, reload },
    });
  });

  afterEach(() => dispose?.());

  const fire = () => {
    const event = new Event('vite:preloadError', { cancelable: true });
    globalThis.dispatchEvent(event);
    return event;
  };

  it('reloads and swallows the error on the first preload failure', () => {
    dispose = installChunkReload(() => 1_000_000);

    const event = fire();

    expect(reload).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
    expect(sessionStorage.getItem(KEY)).toBe('1000000');
  });

  it.each([
    { name: 'inside the cooldown', last: 990_000, reloads: 0 },
    { name: 'after the cooldown', last: 900_000, reloads: 1 },
  ])('reloads $reloads time(s) $name', ({ last, reloads }) => {
    sessionStorage.setItem(KEY, String(last));
    dispose = installChunkReload(() => 1_000_000);

    fire();

    expect(reload).toHaveBeenCalledTimes(reloads);
  });

  it('stops listening once disposed', () => {
    installChunkReload(() => 1_000_000)();
    dispose = () => {};

    fire();

    expect(reload).not.toHaveBeenCalled();
  });
});
