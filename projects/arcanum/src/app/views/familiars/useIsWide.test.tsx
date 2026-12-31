import { act, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useIsWide } from './useIsWide';

let width = 0;
let resized: () => void = () => {};
const disconnect = vi.fn();

function Probe() {
  const [measure, wide] = useIsWide(1300);
  return <div ref={measure}>{wide ? 'wide' : 'narrow'}</div>;
}

describe('useIsWide', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it('follows the width of its element, and stops when it goes', () => {
    width = 1299;
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => width);
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(callback: () => void) {
          resized = callback;
        }
        observe = vi.fn();
        disconnect = disconnect;
      },
    );

    const { unmount } = render(<Probe />);
    expect(screen.getByText('narrow')).toBeInTheDocument();
    width = 1300;
    act(() => resized());
    expect(screen.getByText('wide')).toBeInTheDocument();
    unmount();
    expect(disconnect).toHaveBeenCalled();
  });
});
