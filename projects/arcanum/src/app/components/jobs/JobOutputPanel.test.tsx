import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { JobOutputPanel } from './JobOutputPanel';
import { job } from './jobsFixture';

const mocks = vi.hoisted(() => ({ lines: [] as string[] }));
vi.mock('./useJobOutput', () => ({
  MAX_OUTPUT_LINES: 5000,
  useJobOutput: () => ({ lines: mocks.lines.map((line, at) => ({ line, offset: at })), truncated: false, ended: false, error: '', retry: vi.fn() }),
}));

const running = job({ state: 'running', finishedAt: undefined });

/** The output's element, in a layout where each line is 10 px tall and 50 px show. */
function log(): HTMLElement {
  const element = screen.getByLabelText('Output');
  Object.defineProperties(element, {
    scrollHeight: { configurable: true, get: () => mocks.lines.length * 10 },
    clientHeight: { configurable: true, value: 50 },
  });
  return element;
}

describe('JobOutputPanel', () => {
  beforeEach(() => {
    mocks.lines = Array.from({ length: 20 }, (_, at) => `line ${at}`);
  });

  it('follows the end of the output, unless the reader has scrolled away from it', () => {
    const { rerender } = render(<JobOutputPanel job={running} />);
    const print = (line: string) => {
      mocks.lines = [...mocks.lines, line];
      rerender(<JobOutputPanel job={{ ...running }} />);
    };
    const element = log();
    print('more');
    expect(element.scrollTop).toBe(210);

    element.scrollTop = 40;
    fireEvent.scroll(element);
    print('and more');
    expect(element.scrollTop).toBe(40);

    // Close to the end counts as at it.
    element.scrollTop = 220 - 50 - 8;
    fireEvent.scroll(element);
    print('the last');
    expect(element.scrollTop).toBe(230);
  });
});
