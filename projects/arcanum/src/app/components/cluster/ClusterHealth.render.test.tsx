import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ClusterHealth } from './ClusterHealth';
import type { ClusterDataCache, ClusterHealthResponse, NodeResource, ProblemPod, WarningEvent } from './types';

const streamCommandMock = vi.fn();
const refreshJobsMock = vi.hoisted(() => vi.fn());
vi.mock('../jobs/jobStore', () => ({ refreshJobs: refreshJobsMock }));

vi.mock('../../lib/command-stream', () => ({
  streamCommand: (...args: unknown[]) => streamCommandMock(...args),
  buildStreamCallbacks: (setOutput: (fn: (prev: { text: string; stream: string }[]) => { text: string; stream: string }[]) => void) => ({
    onOutput: (text: string, stream: string) => setOutput(prev => [...prev, { text, stream }]),
    onDone: (exitCode: number, duration: string) => setOutput(prev => [...prev, { text: `exit ${exitCode} in ${duration}`, stream: 'success' }]),
    onError: (message: string) => setOutput(prev => [...prev, { text: `Error: ${message}`, stream: 'stderr' }]),
  }),
  nowTimestamp: () => '12:00:00',
}));

vi.mock('../SessionOutputPane', () => ({
  SessionOutputPane: ({ output, running }: { output: { text: string }[]; running: boolean }) => (
    <div data-testid="session-output" data-running={String(running)}>
      {output.map(line => line.text).join('\n')}
    </div>
  ),
}));

afterEach(() => {
  vi.restoreAllMocks();
  streamCommandMock.mockReset();
});

const healthyHealth: ClusterHealthResponse = {
  available: true,
  nodes: { ready: 3, total: 3 },
  pods: { running: 10, pending: 0, failed: 0, total: 10 },
};

function makeCache(overrides: Partial<ClusterDataCache> = {}): ClusterDataCache {
  return {
    loaded: true,
    health: healthyHealth,
    charts: [],
    releases: [],
    drifts: [],
    problemPods: [],
    nodeResources: [],
    events: [],
    ...overrides,
  };
}

function makePod(overrides: Partial<ProblemPod> = {}): ProblemPod {
  return {
    name: 'api-7d9f',
    namespace: 'default',
    status: 'Waiting',
    reason: 'CrashLoopBackOff',
    restarts: 2,
    image: 'registry.local/team/api:1.2.3',
    node: 'worker-a',
    age: '10m',
    ...overrides,
  };
}

function makeNode(overrides: Partial<NodeResource> = {}): NodeResource {
  return {
    name: 'worker-a',
    cpuUsage: '1500m',
    cpuTotal: '2',
    cpuPct: 75,
    memUsage: '3Gi',
    memTotal: '4Gi',
    memPct: 90,
    condition: 'MemoryPressure',
    ...overrides,
  };
}

function makeEvent(overrides: Partial<WarningEvent> = {}): WarningEvent {
  return {
    type: 'Warning',
    reason: 'BackOff',
    object: 'pod/api',
    message: 'Back-off restarting failed container',
    count: 3,
    firstSeen: new Date().toISOString(),
    lastSeen: new Date().toISOString(),
    namespace: 'default',
    ...overrides,
  };
}

describe('ClusterHealth render states', () => {
  it('renders the loading state while health data is loading', () => {
    const { container } = render(<ClusterHealth cache={makeCache({ loaded: false })} expanded={false} />);

    expect(screen.getByText('Loading health data...')).toBeInTheDocument();
    expect(container.querySelectorAll('.animate-pulse')).toHaveLength(3);
  });

  it('renders the unavailable banner with default and backend error text', () => {
    const unavailable = {
      available: false,
      nodes: { ready: 0, total: 0 },
      pods: { running: 0, pending: 0, failed: 0, total: 0 },
    };
    const { rerender } = render(<ClusterHealth cache={makeCache({ health: unavailable })} expanded={false} />);
    expect(screen.getByText('kubectl not found')).toBeInTheDocument();

    rerender(<ClusterHealth cache={makeCache({ health: { ...unavailable, error: 'kubectl timed out' } })} expanded />);
    expect(screen.getByText('kubectl timed out')).toBeInTheDocument();
  });

  it('renders the expanded healthy empty sections', () => {
    render(<ClusterHealth cache={makeCache()} expanded />);

    expect(screen.getByText('Problem Pods')).toBeInTheDocument();
    expect(screen.getByText('All pods healthy ✓')).toBeInTheDocument();
    expect(screen.getByText('Warning Events')).toBeInTheDocument();
    expect(screen.getByText('No warning events')).toBeInTheDocument();
    expect(screen.getByText('Node Resources')).toBeInTheDocument();
    expect(screen.getByText('No resource data')).toBeInTheDocument();
    expect(screen.queryByText('Output')).not.toBeInTheDocument();
  });

  it('renders narrow problem pod, node, and event details', () => {
    render(
      <ClusterHealth
        cache={makeCache({
          problemPods: [makePod({ reason: 'ImagePullBackOff', restarts: 0, image: '' })],
          nodeResources: [makeNode()],
          events: [makeEvent()],
        })}
        expanded={false}
      />,
    );

    expect(screen.getByText('api-7d9f')).toBeInTheDocument();
    expect(screen.getByText('ImagePullBackOff')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete Pod' })).not.toBeInTheDocument();
    expect(screen.getByText('worker-a')).toBeInTheDocument();
    expect(screen.getByText('⚠ MemoryPressure')).toBeInTheDocument();
    expect(screen.getByText('pod/api BackOff')).toBeInTheDocument();
  });

  it('renders expanded node resource details beside the health feed', () => {
    render(<ClusterHealth cache={makeCache({ nodeResources: [makeNode({ cpuPct: 55, memPct: 65, condition: '' })] })} expanded />);

    expect(screen.getByText('All pods healthy ✓')).toBeInTheDocument();
    expect(screen.getByText('worker-a')).toBeInTheDocument();
    expect(screen.getByText('55%')).toBeInTheDocument();
    expect(screen.getByText('65%')).toBeInTheDocument();
    expect(screen.queryByText('No resource data')).not.toBeInTheDocument();
  });

  it('streams pod logs and shows inline output in expanded mode', async () => {
    streamCommandMock.mockImplementation(async ({ onJob, onOutput, onDone }) => {
      onJob();
      onOutput('log line', 'stdout');
      onDone(0, '1s');
      return { exitCode: 0, duration: '1s', output: [] };
    });

    render(<ClusterHealth cache={makeCache({ problemPods: [makePod()] })} expanded />);

    await userEvent.click(screen.getByRole('button', { name: 'View Logs' }));

    await waitFor(() => {
      expect(streamCommandMock).toHaveBeenCalledWith(expect.objectContaining({
        command: 'kubectl logs api-7d9f -n default --tail=100',
        repo: '/tmp',
      }));
    });
    expect(screen.getByText('Output')).toBeInTheDocument();
    expect(screen.getByTestId('session-output')).toHaveTextContent('$ kubectl logs api-7d9f -n default --tail=100');
    expect(screen.getByTestId('session-output')).toHaveTextContent('log line');
    expect(screen.getByTestId('session-output')).toHaveTextContent('exit 0 in 1s');
    expect(refreshJobsMock).toHaveBeenCalledOnce();
  });

  it('streams describe output in narrow mode', async () => {
    streamCommandMock.mockResolvedValue({ exitCode: 0, duration: '2s', output: [] });

    render(<ClusterHealth cache={makeCache({ problemPods: [makePod()] })} expanded={false} />);

    await userEvent.click(screen.getByRole('button', { name: 'Describe' }));

    await waitFor(() => {
      expect(streamCommandMock).toHaveBeenCalledWith(expect.objectContaining({
        command: 'kubectl describe pod api-7d9f -n default',
      }));
    });
    expect(screen.getByText('Output')).toBeInTheDocument();
    expect(screen.getByTestId('session-output')).toHaveTextContent('$ kubectl describe pod api-7d9f -n default');
  });

  it.each([
    { name: 'runs after confirmation', answer: 'Delete', expanded: false, calls: 1 },
    { name: 'runs after confirmation when expanded', answer: 'Delete', expanded: true, calls: 1 },
    { name: 'does nothing when cancelled', answer: 'Cancel', expanded: false, calls: 0 },
  ])('Delete Pod $name', async ({ answer, expanded, calls }) => {
    streamCommandMock.mockResolvedValue({ exitCode: 0, duration: '1s', output: [] });
    render(<ClusterHealth cache={makeCache({ problemPods: [makePod()] })} expanded={expanded} />);

    await userEvent.click(screen.getByRole('button', { name: 'Delete Pod' }));
    expect(screen.getByRole('alertdialog')).toHaveTextContent('Delete pod "api-7d9f" in namespace "default"?');
    expect(streamCommandMock).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: answer }));

    expect(streamCommandMock).toHaveBeenCalledTimes(calls);
  });

  it('streams delete output and prevents overlapping pod actions', async () => {
    let resolveStream: (value: unknown) => void = () => {};
    streamCommandMock.mockImplementation(() => new Promise(resolve => {
      resolveStream = resolve;
    }));

    render(<ClusterHealth cache={makeCache({ problemPods: [makePod()] })} expanded={false} />);

    await userEvent.click(screen.getByRole('button', { name: 'Delete Pod' }));
    await userEvent.click(screen.getByRole('button', { name: 'Delete' }));
    await userEvent.click(screen.getByRole('button', { name: 'Describe' }));

    expect(streamCommandMock).toHaveBeenCalledTimes(1);
    expect(streamCommandMock).toHaveBeenCalledWith(expect.objectContaining({
      command: 'kubectl delete pod api-7d9f -n default',
    }));

    await act(async () => {
      resolveStream({ exitCode: 0, duration: '1s', output: [] });
    });
  });

  it('renders stream errors in the output pane', async () => {
    streamCommandMock.mockRejectedValue(new Error('permission denied'));

    render(<ClusterHealth cache={makeCache({ problemPods: [makePod()] })} expanded={false} />);

    await userEvent.click(screen.getByRole('button', { name: 'View Logs' }));

    await waitFor(() => {
      expect(screen.getByTestId('session-output')).toHaveTextContent('Error: permission denied');
    });
  });
});
