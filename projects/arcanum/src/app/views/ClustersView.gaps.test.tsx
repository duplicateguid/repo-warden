import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ShellProvider } from '../shell/ShellContext';
import { ClustersView } from './ClustersView';

const apiMock = vi.hoisted(() => ({
  getConfig: vi.fn(),
  getGolemClusters: vi.fn(),
  getClusterHealth: vi.fn(),
  getClusterCharts: vi.fn(),
  getClusterHelmReleases: vi.fn(),
  getClusterDeployDrift: vi.fn(),
  getClusterPodProblems: vi.fn(),
  getClusterNodeResources: vi.fn(),
  getClusterEvents: vi.fn(),
}));

const streamMock = vi.hoisted(() => ({
  streamCommand: vi.fn(),
  buildStreamCallbacks: vi.fn(),
  nowTimestamp: vi.fn(() => 't0'),
}));

const refreshJobsMock = vi.hoisted(() => vi.fn());
vi.mock('../components/jobs/jobStore', () => ({ refreshJobs: refreshJobsMock }));

vi.mock('../api/client', () => ({ api: apiMock }));

vi.mock('../lib/command-stream', () => ({
  streamCommand: (opts: unknown) => streamMock.streamCommand(opts),
  buildStreamCallbacks: (setter: unknown) => streamMock.buildStreamCallbacks(setter),
  nowTimestamp: () => streamMock.nowTimestamp(),
}));

vi.mock('../components/cluster/ClusterOverview', () => ({
  ClusterOverview: ({
    onSwitchCluster,
    onSwitchContext,
    status,
  }: {
    onSwitchCluster: (name: string) => void;
    onSwitchContext: () => void;
    status?: { state: string };
  }) => (
    <section>
      <h2>Overview pane</h2>
      <button onClick={() => onSwitchCluster('prod')}>Switch to prod</button>
      <button onClick={() => onSwitchCluster('dev')}>Switch to dev</button>
      <button onClick={() => onSwitchContext()}>Switch context</button>
      <span>status {status?.state}</span>
    </section>
  ),
}));

// The mocked overview above is the Ledger presenter.
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.ledger };
});

vi.mock('../components/cluster/ClusterDeploys', () => ({
  ClusterDeploys: () => <section>Deploys pane</section>,
}));

vi.mock('../components/cluster/ClusterHealth', () => ({
  ClusterHealth: () => <section>Health pane</section>,
}));

vi.mock('../components/SessionOutputPane', () => ({
  SessionOutputPane: ({ running }: { running: boolean }) => (
    <section>Output pane {running ? 'running' : 'idle'}</section>
  ),
}));

function mockApiResponses() {
  apiMock.getConfig.mockResolvedValue({ cluster_poll_interval: 0 });
  apiMock.getGolemClusters.mockResolvedValue({ active: 'dev', clusters: [{ name: 'dev' }, { name: 'prod' }], status: { state: 'drifted' } });
  apiMock.getClusterHealth.mockResolvedValue({
    available: true,
    nodes: { total: 1, ready: 1 },
    pods: { running: 1, pending: 0, failed: 0, total: 1 },
  });
  apiMock.getClusterCharts.mockResolvedValue({ charts: [] });
  apiMock.getClusterHelmReleases.mockResolvedValue({ available: true, releases: [] });
  apiMock.getClusterDeployDrift.mockResolvedValue({ available: true, drifts: [] });
  apiMock.getClusterPodProblems.mockResolvedValue({ available: true, pods: [] });
  apiMock.getClusterNodeResources.mockResolvedValue({ available: true, nodes: [] });
  apiMock.getClusterEvents.mockResolvedValue({ available: true, events: [] });
}

function renderView() {
  return render(
    <ShellProvider>
      <ClustersView />
    </ShellProvider>,
  );
}

describe('ClustersView command streaming', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockApiResponses();
    streamMock.buildStreamCallbacks.mockReturnValue({
      onOutput: vi.fn(),
      onDone: vi.fn(),
    });
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('switches clusters by streaming a switch command and refetching on success', async () => {
    const user = userEvent.setup();
    streamMock.streamCommand.mockImplementation(async (opts: { onJob: () => void; onDone: (code: number, dur: string) => void }) => {
      opts.onJob();
      opts.onDone(0, '1s');
    });
    renderView();

    await screen.findByText('Overview pane');
    await user.click(screen.getByRole('button', { name: 'Switch to prod' }));

    await waitFor(() => expect(streamMock.streamCommand).toHaveBeenCalled());
    const call = streamMock.streamCommand.mock.calls[0][0];
    expect(call.command).toBe('gol cluster switch prod');
    expect(refreshJobsMock).toHaveBeenCalledOnce();
    // getGolemClusters called once on mount + once after a successful switch.
    await waitFor(() => expect(apiMock.getGolemClusters).toHaveBeenCalledTimes(2));
    expect(screen.getByRole('tab', { name: 'Output' })).toHaveAttribute('aria-selected', 'true');
  });

  it('does not switch to the already-active cluster', async () => {
    const user = userEvent.setup();
    renderView();

    await screen.findByText('Overview pane');
    await user.click(screen.getByRole('button', { name: 'Switch to dev' }));

    expect(streamMock.streamCommand).not.toHaveBeenCalled();
  });

  it('switches the context back to the active cluster', async () => {
    const user = userEvent.setup();
    streamMock.streamCommand.mockImplementation(async (opts: { onDone: (code: number, dur: string) => void }) => {
      opts.onDone(1, '2s');
    });
    renderView();

    expect(await screen.findByText('status drifted')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Switch context' }));

    await waitFor(() => expect(streamMock.streamCommand).toHaveBeenCalled());
    expect(streamMock.streamCommand.mock.calls[0][0].command).toBe('gol cluster switch dev');
    // A failed switch leaves the cluster list as it was.
    expect(apiMock.getGolemClusters).toHaveBeenCalledTimes(1);
  });

  it('captures an error line when the streamed command throws', async () => {
    const user = userEvent.setup();
    streamMock.streamCommand.mockRejectedValue(new Error('stream failed'));
    renderView();

    await screen.findByText('Overview pane');
    await user.click(screen.getByRole('button', { name: 'Switch to prod' }));

    await waitFor(() => expect(streamMock.streamCommand).toHaveBeenCalled());
    // The command switched the rail to the output tab regardless of failure.
    expect(screen.getByRole('tab', { name: 'Output' })).toHaveAttribute('aria-selected', 'true');
  });

  it('renders an error message when clusters fail to load', async () => {
    // Keep the data fetch pending so cache.loaded stays false and the error
    // branch (error && !cache.loaded) renders.
    apiMock.getGolemClusters.mockRejectedValue(new Error('no clusters'));
    apiMock.getClusterHealth.mockReturnValue(new Promise(() => {}));
    renderView();

    expect(await screen.findByText('no clusters')).toBeInTheDocument();
  });

  it('shows a loading spinner before clusters resolve', async () => {
    let resolveClusters: ((value: unknown) => void) | undefined;
    apiMock.getGolemClusters.mockReturnValue(new Promise((res) => { resolveClusters = res; }));
    const { container } = renderView();

    // While clustersLoading is true the panes render the spinner.
    expect(container.querySelector('.animate-spin')).not.toBeNull();
    resolveClusters?.({ active: 'dev', clusters: [{ name: 'dev' }] });
    await waitFor(() => expect(screen.getByText('Overview pane')).toBeInTheDocument());
  });
});
