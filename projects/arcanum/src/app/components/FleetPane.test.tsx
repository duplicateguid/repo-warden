import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { FleetPane } from './FleetPane';
import type { OutputLine } from '../lib/session-output';
import type { StreamCommandOptions, StreamResult } from '../lib/command-stream';

const commandStreamMocks = vi.hoisted(() => ({
  streamCommand: vi.fn(),
  followCommand: vi.fn(),
  listJobs: vi.fn(),
  refreshJobs: vi.fn(),
}));

vi.mock('./jobs/jobStore', () => ({ refreshJobs: commandStreamMocks.refreshJobs }));

const sheetMocks = vi.hoisted(() => ({
  lastInteractEvent: undefined as { preventDefault: ReturnType<typeof vi.fn> } | undefined,
}));

vi.mock('lucide-react', () => ({
  Loader2: () => <span data-testid="loader-icon" />,
  X: () => <span data-testid="x-icon" />,
  Zap: () => <span data-testid="zap-icon" />,
}));

vi.mock('@loom/ui/sheet', () => ({
  Sheet: ({ children, open, onOpenChange }: { children: React.ReactNode; open: boolean; onOpenChange: (open: boolean) => void }) => (
    open
      ? (
          <section data-testid="sheet">
            <button type="button" data-testid="sheet-close" onClick={() => onOpenChange(false)}>sheet close</button>
            <button type="button" data-testid="sheet-open" onClick={() => onOpenChange(true)}>sheet open</button>
            {children}
          </section>
        )
      : null
  ),
  SheetContent: ({ children, onEscapeKeyDown, onInteractOutside }: {
    children: React.ReactNode;
    onEscapeKeyDown: () => void;
    onInteractOutside: (event: { preventDefault: () => void }) => void;
  }) => (
    <aside data-testid="sheet-content">
      <button
        type="button"
        data-testid="interact-outside"
        onClick={() => {
          const event = { preventDefault: vi.fn() };
          sheetMocks.lastInteractEvent = event;
          onInteractOutside(event);
        }}
      >
        outside
      </button>
      <button type="button" data-testid="escape-key" onClick={onEscapeKeyDown}>escape</button>
      {children}
    </aside>
  ),
}));

vi.mock('./SessionOutputPane', () => ({
  SessionOutputPane: ({ emptyMessage, output, outputRef, running }: {
    emptyMessage: string;
    output: OutputLine[];
    outputRef?: React.MutableRefObject<HTMLDivElement | null>;
    running: boolean;
  }) => (
    <div
      data-testid="output-pane"
      ref={(node) => {
        if (node && outputRef) {
          Object.defineProperty(node, 'scrollHeight', { configurable: true, value: 123 });
          outputRef.current = node;
        }
      }}
    >
      <span data-testid="empty-message">{emptyMessage}</span>
      <span data-testid="running-state">{running ? 'running' : 'idle'}</span>
      <span data-testid="output-count">{output.length}</span>
      {output.map((line, index) => (
        <div key={`${line.stream}-${index}`} data-stream={line.stream}>{line.text}</div>
      ))}
    </div>
  ),
}));

vi.mock('../api/client', () => ({ api: { listJobs: commandStreamMocks.listJobs } }));

vi.mock('../lib/command-stream', () => ({
  streamCommand: commandStreamMocks.streamCommand,
  followCommand: commandStreamMocks.followCommand,
  resumedCommandLine: (job: { label: string }) => ({ text: `$ ${job.label}`, stream: 'command' }),
  nowTimestamp: () => '12:34:56',
  buildStreamCallbacks: (setOutput: (fn: (prev: OutputLine[]) => OutputLine[]) => void) => ({
    onOutput: (text: string, stream: string) => setOutput(prev => [...prev, { text, stream }]),
    onDone: (exitCode: number, duration: string) => setOutput(prev => [
      ...prev,
      { text: exitCode === 0 ? `✓ Done (${duration})` : `✗ Exit ${exitCode} (${duration})`, stream: exitCode === 0 ? 'success' : 'error' },
    ]),
    onError: (message: string) => setOutput(prev => [...prev, { text: `Error: ${message}`, stream: 'stderr' }]),
  }),
}));

function resolvedStreamResult(command = 'ok'): StreamResult {
  return { exitCode: 0, duration: '1s', output: [{ text: command, stream: 'stdout' }] };
}

describe('FleetPane', () => {
  beforeEach(() => {
    commandStreamMocks.streamCommand.mockReset();
    commandStreamMocks.streamCommand.mockResolvedValue(resolvedStreamResult());
    commandStreamMocks.followCommand.mockReset();
    commandStreamMocks.listJobs.mockReset().mockResolvedValue({ jobs: [] });
    sheetMocks.lastInteractEvent = undefined;
  });

  const fleetJob = { id: 'job-1', kind: 'command', label: 'arc cantrip run prune', state: 'running' };

  it('picks up a fleet run from before the page was loaded, and asks to be opened', async () => {
    // Newer, and shown by the clusters view.
    commandStreamMocks.listJobs.mockResolvedValue({ jobs: [{ ...fleetJob, id: 'job-2', label: 'kubectl get pods' }, fleetJob] });
    commandStreamMocks.followCommand.mockImplementation(async (options: StreamCommandOptions) => {
      options.onOutput?.('pruned', 'stdout');
      return resolvedStreamResult();
    });
    const onResume = vi.fn();

    render(<FleetPane open onClose={vi.fn()} onResume={onResume} />);

    expect(await screen.findByText('pruned')).toBeInTheDocument();
    expect(screen.getByText('$ arc cantrip run prune')).toBeInTheDocument();
    expect(commandStreamMocks.followCommand).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ job: fleetJob }));
    expect(onResume).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(screen.getByTestId('running-state')).toHaveTextContent('idle'));
  });

  it('reads the jobs again once a command is started as one', async () => {
    commandStreamMocks.streamCommand.mockImplementation(async (options: StreamCommandOptions) => {
      options.onJob?.();
      return resolvedStreamResult();
    });

    render(<FleetPane open onClose={vi.fn()} pendingCommand="first" />);

    await waitFor(() => expect(commandStreamMocks.refreshJobs).toHaveBeenCalledTimes(1));
  });

  it('drops a command picked while a resumed run shows, and says so', async () => {
    commandStreamMocks.listJobs.mockResolvedValue({ jobs: [fleetJob] });
    let finish!: (value: StreamResult) => void;
    commandStreamMocks.followCommand.mockReturnValue(new Promise<StreamResult>((resolve) => { finish = resolve; }));
    const onCommandConsumed = vi.fn();
    const { rerender } = render(<FleetPane open onClose={vi.fn()} onCommandConsumed={onCommandConsumed} />);
    expect(await screen.findByText('$ arc cantrip run prune')).toBeInTheDocument();

    rerender(<FleetPane open onClose={vi.fn()} pendingCommand="arc cantrip run gc" onCommandConsumed={onCommandConsumed} />);

    expect(screen.getByText('Not started: arc cantrip run gc (a run is already in progress)')).toHaveAttribute('data-stream', 'stderr');
    expect(onCommandConsumed).toHaveBeenCalledTimes(1);
    await act(async () => finish(resolvedStreamResult()));
    expect(commandStreamMocks.streamCommand).not.toHaveBeenCalled();
  });

  it('picks nothing up once a command was started here', async () => {
    let arrive!: (value: unknown) => void;
    commandStreamMocks.listJobs.mockReturnValue(new Promise((resolve) => { arrive = resolve; }));
    commandStreamMocks.streamCommand.mockImplementation(() => new Promise<StreamResult>(() => {}));

    render(<FleetPane open onClose={vi.fn()} pendingCommand="arc cantrip run prune" />);
    await act(async () => arrive({ jobs: [fleetJob] }));

    expect(commandStreamMocks.streamCommand).toHaveBeenCalledTimes(1);
    expect(commandStreamMocks.followCommand).not.toHaveBeenCalled();
  });

  it('renders nothing meaningful while closed', () => {
    render(<FleetPane open={false} onClose={vi.fn()} />);

    expect(screen.queryByText('Fleet Operations')).not.toBeInTheDocument();
    expect(screen.queryByTestId('output-pane')).not.toBeInTheDocument();
    expect(commandStreamMocks.streamCommand).not.toHaveBeenCalled();
  });

  it('renders the open pane with idle output', () => {
    render(<FleetPane open onClose={vi.fn()} />);

    expect(screen.getByText('Fleet Operations')).toBeInTheDocument();
    expect(screen.getByTestId('zap-icon')).toBeInTheDocument();
    expect(screen.getByTestId('empty-message')).toHaveTextContent('Fleet command output will appear here');
    expect(screen.getByTestId('running-state')).toHaveTextContent('idle');
    expect(screen.getByTestId('output-count')).toHaveTextContent('0');
  });

  it('runs a pending command, streams output, auto-scrolls while running, and marks done', async () => {
    let capturedOptions: StreamCommandOptions | undefined;
    let resolveStream: ((value: StreamResult) => void) | undefined;
    commandStreamMocks.streamCommand.mockImplementation((options: StreamCommandOptions) => {
      capturedOptions = options;
      return new Promise<StreamResult>((resolve) => {
        resolveStream = resolve;
      });
    });
    const onCommandConsumed = vi.fn();

    render(<FleetPane open onClose={vi.fn()} pendingCommand="pnpm test" onCommandConsumed={onCommandConsumed} />);

    await waitFor(() => expect(commandStreamMocks.streamCommand).toHaveBeenCalledTimes(1));
    expect(onCommandConsumed).toHaveBeenCalledTimes(1);
    expect(commandStreamMocks.streamCommand).toHaveBeenCalledWith(expect.objectContaining({
      command: 'pnpm test',
      repo: '/tmp',
      source: 'fleet',
    }));
    expect(screen.getByText('$ pnpm test')).toBeInTheDocument();
    expect(screen.getByText('$ pnpm test')).toHaveAttribute('data-stream', 'command');
    expect(screen.getByTestId('running-state')).toHaveTextContent('running');
    expect(screen.getByTestId('loader-icon')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId('output-pane').scrollTop).toBe(123));

    act(() => {
      capturedOptions?.onOutput?.('line one', 'stdout');
    });
    expect(screen.getByText('line one')).toHaveAttribute('data-stream', 'stdout');

    await act(async () => {
      capturedOptions?.onDone?.(0, '1s');
      resolveStream?.(resolvedStreamResult());
    });
    await waitFor(() => expect(screen.getByTestId('running-state')).toHaveTextContent('idle'));
    expect(screen.getByText('✓ Done (1s)')).toHaveAttribute('data-stream', 'success');
  });

  it('separates consecutive command output and clears it when idle', async () => {
    const onCommandConsumed = vi.fn();
    const { rerender } = render(
      <FleetPane open onClose={vi.fn()} pendingCommand="first" onCommandConsumed={onCommandConsumed} />,
    );

    await waitFor(() => expect(screen.getByTestId('running-state')).toHaveTextContent('idle'));
    expect(screen.getByText('$ first')).toBeInTheDocument();

    rerender(<FleetPane open onClose={vi.fn()} pendingCommand="second" onCommandConsumed={onCommandConsumed} />);

    await waitFor(() => expect(commandStreamMocks.streamCommand).toHaveBeenCalledTimes(2));
    expect(onCommandConsumed).toHaveBeenCalledTimes(2);
    expect(screen.getByText('$ second')).toBeInTheDocument();
    expect(screen.getByText('', { selector: '[data-stream="separator"]' })).toBeInTheDocument();

    fireEvent.click(screen.getByText('Clear'));
    expect(screen.queryByText('$ first')).not.toBeInTheDocument();
    expect(screen.queryByText('$ second')).not.toBeInTheDocument();
    expect(screen.getByTestId('output-count')).toHaveTextContent('0');
  });

  it('disables clear while a command is still running', async () => {
    commandStreamMocks.streamCommand.mockImplementation(() => new Promise<StreamResult>(() => {}));

    render(<FleetPane open onClose={vi.fn()} pendingCommand="long running" />);

    await waitFor(() => expect(screen.getByText('Clear')).toBeDisabled());
  });

  it('shows command stream errors and allows clearing them', async () => {
    commandStreamMocks.streamCommand.mockRejectedValue(new Error('boom'));

    render(<FleetPane open onClose={vi.fn()} pendingCommand="explode" />);

    await waitFor(() => expect(screen.getByText('Error: boom')).toHaveAttribute('data-stream', 'stderr'));
    expect(screen.getByTestId('running-state')).toHaveTextContent('idle');
  });

  it('wires close, escape, and outside-interaction handlers', () => {
    const onClose = vi.fn();
    render(<FleetPane open onClose={onClose} />);

    fireEvent.click(screen.getByTestId('sheet-open'));
    expect(onClose).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId('sheet-close'));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId('escape-key'));
    expect(onClose).toHaveBeenCalledTimes(2);

    fireEvent.click(screen.getByTestId('interact-outside'));
    expect(sheetMocks.lastInteractEvent?.preventDefault).toHaveBeenCalledTimes(1);
    expect(onClose).toHaveBeenCalledTimes(2);

    fireEvent.click(screen.getByTestId('x-icon').closest('button') as HTMLButtonElement);
    expect(onClose).toHaveBeenCalledTimes(3);
  });
});
