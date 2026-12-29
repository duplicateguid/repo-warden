import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ClusterDataCache } from '../components/cluster/types';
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

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../shell/skinnedNav', () => ({ ShellRail: () => null }));
vi.mock('../skins/SkinSlot', () => ({
  SkinSlot: ({ cache }: { cache: ClusterDataCache }) => (
    <section>
      <p>health {String(cache.health?.available)}</p>
      <p>charts {cache.charts.map((c) => c.chartName).join()}</p>
      <p>pods {cache.problemPods.map((p) => p.name).join()}</p>
      <p>drifts {cache.drifts.length}</p>
    </section>
  ),
}));

const POLL_SECONDS = 60;
const POLL_MS = POLL_SECONDS * 1000;

function mockResponses() {
  apiMock.getConfig.mockResolvedValue({ cluster_poll_interval: POLL_SECONDS });
  apiMock.getGolemClusters.mockResolvedValue({ active: 'dev', clusters: [{ name: 'dev' }] });
  apiMock.getClusterHealth.mockResolvedValue({
    available: true,
    nodes: { total: 1, ready: 1 },
    pods: { running: 1, pending: 0, failed: 0, total: 1 },
  });
  apiMock.getClusterCharts.mockResolvedValue({ charts: [{ chartName: 'web' }] });
  apiMock.getClusterHelmReleases.mockResolvedValue({ available: true, releases: [] });
  apiMock.getClusterDeployDrift.mockResolvedValue({ available: true, drifts: [{ chartName: 'web' }] });
  apiMock.getClusterPodProblems.mockResolvedValue({ available: true, pods: [{ name: 'pod-1' }] });
  apiMock.getClusterNodeResources.mockResolvedValue({ available: true, nodes: [] });
  apiMock.getClusterEvents.mockResolvedValue({ available: true, events: [] });
}

const settle = () => act(async () => { await vi.advanceTimersByTimeAsync(0); });
const pass = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });
/** One act per interval, as each poll's effects run when its act ends. */
async function passPolls(count: number) {
  for (let i = 0; i < count; i++) await pass(POLL_MS);
}
const focus = () => act(async () => { globalThis.dispatchEvent(new Event('focus')); });
const reads = () => apiMock.getClusterHealth.mock.calls.length;

async function renderView() {
  render(<ShellProvider><ClustersView /></ShellProvider>);
  await settle();
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetAllMocks();
  mockResponses();
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('ClustersView polling', () => {
  it('reads the cluster at the configured interval', async () => {
    await renderView();
    await passPolls(3);
    expect(reads()).toBe(4);
  });

  it('reads it once when polling is turned off', async () => {
    apiMock.getConfig.mockResolvedValue({ cluster_poll_interval: 0 });
    await renderView();
    await passPolls(10);
    await focus();
    expect(reads()).toBe(1);
  });

  it('reads nothing while hidden, and once when shown again', async () => {
    await renderView();
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    await passPolls(4);
    expect(reads()).toBe(1);

    visibility.mockReturnValue('visible');
    // A browser reports both.
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')); });
    await focus();
    expect(reads()).toBe(2);
  });

  it('leaves a recent read alone when the window gets focus', async () => {
    await renderView();
    await focus();
    expect(reads()).toBe(1);
  });
});

describe('ClustersView failed reads', () => {
  it('keeps the health and names the read that failed', async () => {
    apiMock.getClusterEvents.mockRejectedValue(new Error('timeout'));
    await renderView();

    expect(screen.getByText('health true')).toBeInTheDocument();
    expect(screen.getByText('charts web')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Could not read warning events.');
  });

  it('keeps the last known values of a failed read until the next one succeeds', async () => {
    await renderView();
    apiMock.getClusterPodProblems.mockRejectedValueOnce(new Error('timeout'));
    apiMock.getClusterCharts.mockResolvedValue({ charts: [{ chartName: 'api' }] });
    await pass(POLL_MS);
    expect(screen.getByText('charts api')).toBeInTheDocument();
    expect(screen.getByText('pods pod-1')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Could not read problem pods.');

    apiMock.getClusterPodProblems.mockResolvedValue({ available: true, pods: null });
    await pass(POLL_MS);
    expect(screen.getByText('pods')).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('shows the health as unavailable when its own read fails', async () => {
    apiMock.getClusterHealth.mockRejectedValue(new Error('timeout'));
    await renderView();
    expect(screen.getByText('health false')).toBeInTheDocument();
    expect(screen.getByText('charts web')).toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('shows empty lists for answers without any', async () => {
    apiMock.getClusterCharts.mockResolvedValue({ charts: null });
    apiMock.getClusterHelmReleases.mockResolvedValue({ available: false, releases: null });
    apiMock.getClusterDeployDrift.mockResolvedValue({ available: false, drifts: [{ chartName: 'web' }] });
    apiMock.getClusterNodeResources.mockResolvedValue({ available: false, nodes: null });
    apiMock.getClusterEvents.mockResolvedValue({ available: false, events: null });
    await renderView();
    expect(screen.getByText('charts')).toBeInTheDocument();
    expect(screen.getByText('drifts 0')).toBeInTheDocument();
  });

  it('ignores a slow read that ends after a newer one', async () => {
    let answerSlow: (value: unknown) => void = () => {};
    apiMock.getClusterCharts.mockReturnValueOnce(new Promise((resolve) => { answerSlow = resolve; }));
    await renderView();
    await pass(POLL_MS);
    expect(screen.getByText('charts web')).toBeInTheDocument();

    await act(async () => answerSlow({ charts: [{ chartName: 'old' }] }));
    expect(screen.getByText('charts web')).toBeInTheDocument();
  });
});
