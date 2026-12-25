import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createRef } from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { SessionOutputPane } from './SessionOutputPane';

const { measureElementMock, scrollToIndexMock } = vi.hoisted(() => ({
  measureElementMock: vi.fn(),
  scrollToIndexMock: vi.fn(),
}));

vi.mock('@tanstack/react-virtual', () => ({
  useVirtualizer: ({ count }: { count: number }) => ({
    getTotalSize: () => count * 20,
    getVirtualItems: () => Array.from({ length: count }, (_, index) => ({
      index,
      key: String(index),
      start: index * 20,
    })),
    measureElement: measureElementMock,
    scrollToIndex: scrollToIndexMock,
  }),
}));

vi.mock('sonner', () => ({
  toast: { success: vi.fn() },
}));

describe('SessionOutputPane', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal('localStorage', {
      getItem: vi.fn(() => null),
      setItem: vi.fn(),
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('renders collapsed lines without the trailing entry id and exposes the entry id', () => {
    const onExpand = vi.fn();

    const { container } = render(
      <SessionOutputPane
        output={[{ stream: 'collapsed', text: 'hidden output [entry-123]' }]}
        running={false}
        emptyMessage="No output"
        onExpand={onExpand}
      />,
    );

    const collapsedLine = screen.getByText('hidden output');
    expect(collapsedLine).toHaveAttribute('data-entry-id', 'entry-123');
    expect(container).not.toHaveTextContent('[entry-123]');

    collapsedLine.click();
    expect(onExpand).toHaveBeenCalledTimes(1);
  });

  it('renders plain stream lines with timestamps', () => {
    render(
      <SessionOutputPane
        output={[
          { stream: 'command', text: '$ echo hello', timestamp: '12:34:56' },
          { stream: 'success', text: '✓ Done' },
        ]}
        running={false}
        emptyMessage="No output"
      />,
    );

    expect(screen.getByText('12:34:56')).toBeInTheDocument();
    expect(screen.getByText('$ echo hello')).toBeInTheDocument();
    expect(screen.getByText('✓ Done')).toBeInTheDocument();
    expect(screen.getByText('2 lines')).toBeInTheDocument();
  });

  it('shows the empty message and running indicator', () => {
    render(
      <SessionOutputPane
        output={[]}
        running
        emptyMessage={<span>No output yet</span>}
      />,
    );

    expect(screen.getByText('No output yet')).toBeInTheDocument();
    expect(screen.getByText('Running...')).toBeInTheDocument();
  });

  it('auto-scrolls while running and forwards scroll events', () => {
    const onScroll = vi.fn();
    const outputRef = createRef<HTMLDivElement>();

    render(
      <SessionOutputPane
        output={[
          { stream: 'stdout', text: 'first line' },
          { stream: 'stderr', text: 'second line' },
        ]}
        running
        emptyMessage="No output"
        outputRef={outputRef}
        onScroll={onScroll}
      />,
    );

    expect(scrollToIndexMock).toHaveBeenCalledWith(1, { align: 'end' });

    fireEvent.scroll(outputRef.current!);
    expect(onScroll).toHaveBeenCalledTimes(1);
  });

  it('copies command text and command blocks from hover actions', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('navigator', { clipboard: { writeText } });

    render(
      <SessionOutputPane
        output={[
          { stream: 'command', text: '$ npm test' },
          { stream: 'stdout', text: 'passing' },
          { stream: 'success', text: '✓ Done' },
        ]}
        running={false}
        emptyMessage="No output"
      />,
    );

    fireEvent.mouseEnter(screen.getByText('$ npm test').closest('[data-index]')!);

    fireEvent.click(screen.getByTitle('Copy command'));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('npm test'));

    fireEvent.click(screen.getByTitle('Copy output'));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith('$ npm test\npassing\n✓ Done'));
  });
});
