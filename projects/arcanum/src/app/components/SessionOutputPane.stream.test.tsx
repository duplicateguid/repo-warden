import { act, render, screen } from '@testing-library/react';
import { Profiler, useState } from 'react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { buildStreamCallbacks } from '../lib/command-stream';
import type { OutputLine } from '../lib/session-output';
import { SessionOutputPane } from './SessionOutputPane';

const LINES = 200;

let frames: (() => void)[] = [];
let stream: ReturnType<typeof buildStreamCallbacks>;

/** A pane fed the way the command panels feed theirs. */
function Panel() {
  const [output, setOutput] = useState<OutputLine[]>([]);
  stream = buildStreamCallbacks(setOutput);
  return <SessionOutputPane output={output} running emptyMessage="" />;
}

beforeEach(() => {
  frames = [];
  vi.stubGlobal('requestAnimationFrame', (run: () => void) => frames.push(run));
  vi.stubGlobal('cancelAnimationFrame', (id: number) => { frames[id - 1] = () => {}; });
});

afterEach(() => vi.unstubAllGlobals());

it('renders once per animation frame, however many lines arrive in it', async () => {
  const onRender = vi.fn();
  render(<Profiler id="pane" onRender={onRender}><Panel /></Profiler>);
  onRender.mockClear();
  const { onOutput } = stream;

  for (let i = 0; i < LINES; i++) {
    await act(async () => onOutput(`line ${i}`, 'stdout'));
  }
  await act(async () => frames.forEach((run) => run()));

  expect(screen.getByText(`${LINES} lines`)).toBeInTheDocument();
  expect(onRender).toHaveBeenCalledTimes(1);
});
