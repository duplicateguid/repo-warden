import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ClusterOverview } from './ClusterOverview';
import type { GolemCluster, GolemClusterState, GolemClusterStatus } from '../../api/client';
import type { ClusterDataCache, ClusterHealthResponse, HelmRelease } from './types';

vi.mock('./ClusterWidgets', () => ({
  HeroBanner: ({ health, onNavigate }: { health: ClusterHealthResponse; onNavigate: (tab: string) => void }) => (
    <button type="button" onClick={() => onNavigate('health')}>
      Hero {health.nodes.ready}/{health.nodes.total}
    </button>
  ),
  Triptych: ({ deploys }: { deploys?: { today: number; failed: number } }) => (
    <div>Triptych deploys {deploys ? `${deploys.today}/${deploys.failed}` : 'none'}</div>
  ),
  TriptychSkeleton: () => <div>Triptych skeleton</div>,
  KubectlMissingBanner: ({ message }: { message?: string }) => <div>Kubectl missing: {message}</div>,
  YourApps: ({ charts }: { charts: { chartName: string }[] }) => <div>Your apps: {charts.map((chart) => chart.chartName).join(', ')}</div>,
}));

const healthyHealth: ClusterHealthResponse = {
  available: true,
  nodes: { ready: 2, total: 3 },
  pods: { running: 8, pending: 1, failed: 1, total: 10 },
};

const unavailableHealth: ClusterHealthResponse = {
  available: false,
  error: 'kubectl is not installed',
  nodes: { ready: 0, total: 0 },
  pods: { running: 0, pending: 0, failed: 0, total: 0 },
};

const activeClusterData: GolemCluster = {
  name: 'prod',
  kubeContext: 'prod-context',
  registries: ['registry-a', 'registry-b'],
};

const INSTALL_HINT = 'gol plugin install cluster';

function makeStatus(state: GolemClusterState): GolemClusterStatus {
  return { state, currentContext: 'other-context', expectedContext: 'prod-context', remedy: '' };
}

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

function makeRelease(name: string, updated: string, status: string): HelmRelease {
  return {
    name,
    namespace: 'default',
    revision: '1',
    updated,
    status,
    chart: `${name}-chart`,
    app_version: '1.0.0',
  };
}

function renderOverview({
  cache = makeCache(),
  clusters = [activeClusterData],
  activeCluster = 'prod',
  clusterData = activeClusterData,
  running = false,
  status,
}: {
  cache?: ClusterDataCache;
  clusters?: GolemCluster[];
  activeCluster?: string;
  clusterData?: GolemCluster;
  running?: boolean;
  status?: GolemClusterStatus;
} = {}) {
  const handlers = {
    onNavigate: vi.fn(),
    onSwitchCluster: vi.fn(),
    onSwitchContext: vi.fn(),
  };

  render(
    <ClusterOverview
      cache={cache}
      onNavigate={handlers.onNavigate}
      clusters={clusters}
      activeCluster={activeCluster}
      activeClusterData={clusterData}
      onSwitchCluster={handlers.onSwitchCluster}
      status={status}
      onSwitchContext={handlers.onSwitchContext}
      running={running}
    />,
  );

  return handlers;
}

describe('ClusterOverview render states', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it.each([
    {
      name: 'loading cluster data',
      cache: makeCache({ loaded: false, health: null }),
      expectedText: 'Connecting to cluster...',
      absentText: 'Hero',
    },
    {
      name: 'unavailable health data',
      cache: makeCache({ health: unavailableHealth }),
      expectedText: 'Kubectl missing: kubectl is not installed',
      absentText: 'Triptych deploys',
    },
    {
      name: 'loaded without health data',
      cache: makeCache({ health: null }),
      expectedText: 'Active Cluster',
      absentText: 'Hero',
    },
  ])('renders the %s state', ({ cache, expectedText, absentText }) => {
    renderOverview({ cache });

    expect(screen.getByText(expectedText)).toBeInTheDocument();
    expect(screen.queryByText(new RegExp(absentText))).not.toBeInTheDocument();
  });

  it('renders active cluster details, apps, health widgets, and today deploy counts', () => {
    const today = new Date().toISOString();
    const yesterday = new Date(Date.now() - 86_400_000).toISOString();
    const throwingDate = {
      toString() {
        throw new Error('bad date');
      },
    } as unknown as string;

    const cache = makeCache({
      charts: [{ chartName: 'orders', chartVersion: '1.2.3', repoPath: 'helm-charts/orders', repoName: 'apps' }],
      releases: [
        makeRelease('successful', today, 'deployed'),
        makeRelease('failed', today, 'failed'),
        makeRelease('old', yesterday, 'failed'),
        makeRelease('invalid', throwingDate, 'failed'),
      ],
    });

    const handlers = renderOverview({ cache });

    fireEvent.click(screen.getByRole('button', { name: 'Hero 2/3' }));
    expect(handlers.onNavigate).toHaveBeenCalledWith('health');
    expect(screen.getByText('Triptych deploys 2/1')).toBeInTheDocument();
    expect(screen.getByText('Your apps: orders')).toBeInTheDocument();
    expect(screen.getByText('prod')).toBeInTheDocument();
    expect(screen.getByText('prod-context')).toBeInTheDocument();
    expect(screen.getByText('registry-a, registry-b')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Refresh Configs/i })).not.toBeInTheDocument();
    expect(screen.queryByText(/Master:|Control Plane:/)).not.toBeInTheDocument();
  });

  it('renders an alphabetical cluster switcher and switches only inactive clusters', () => {
    const clusters = [
      activeClusterData,
      { ...activeClusterData, name: 'dev', kubeContext: 'dev-context' },
      { ...activeClusterData, name: 'stage', kubeContext: 'stage-context' },
    ];
    const handlers = renderOverview({ clusters });
    const buttons = screen.getAllByRole('button').slice(-3);

    expect(buttons.map((button) => button.textContent)).toEqual(['dev', 'prod(active)', 'stage']);
    expect(screen.getByRole('button', { name: /prod.*active/i })).toBeDisabled();

    fireEvent.click(screen.getByRole('button', { name: /dev/i }));
    expect(handlers.onSwitchCluster).toHaveBeenCalledWith('dev');
  });

  it('disables inactive cluster switching while running', () => {
    const clusters = [activeClusterData, { ...activeClusterData, name: 'dev' }];

    renderOverview({ clusters, running: true, status: makeStatus('drifted') });

    expect(screen.getByRole('button', { name: /dev/i })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Switch context' })).toBeDisabled();
  });

  it.each<{ state: GolemClusterState; badge: string | null }>([
    { state: 'aligned', badge: 'Context aligned' },
    { state: 'drifted', badge: 'Context drifted' },
    { state: 'unknown', badge: 'Context unknown' },
    { state: 'not-applicable', badge: null },
    { state: 'no-active-cluster', badge: null },
    { state: 'unavailable', badge: null },
  ])('shows the context badge for the $state state', ({ state, badge }) => {
    renderOverview({ status: makeStatus(state) });

    const badges = screen.queryAllByText(/^Context (aligned|drifted|unknown)$/);
    expect(badges.map((node) => node.textContent)).toEqual(badge ? [badge] : []);
    expect(screen.queryByRole('button', { name: 'Switch context' }) !== null).toBe(state === 'drifted');
    expect(screen.queryByText(INSTALL_HINT) !== null).toBe(state === 'unavailable');
  });

  it('shows both contexts on drift and offers to switch back', () => {
    const handlers = renderOverview({ status: makeStatus('drifted') });

    expect(screen.getByText('other-context')).toBeInTheDocument();
    expect(screen.getByText('Expected context:')).toHaveTextContent('Expected context: prod-context');
    fireEvent.click(screen.getByRole('button', { name: 'Switch context' }));
    expect(handlers.onSwitchContext).toHaveBeenCalledTimes(1);
  });

  it('labels a missing current context and exposes the remedy', () => {
    renderOverview({ status: { ...makeStatus('drifted'), currentContext: '', remedy: 'gol cluster switch prod' } });

    expect(screen.getByText('none')).toBeInTheDocument();
    expect(screen.getByText('Context drifted')).toHaveAttribute('title', 'gol cluster switch prod');
  });

  it('disables cluster switching when the cluster plugin is unavailable', () => {
    const clusters = [activeClusterData, { ...activeClusterData, name: 'dev' }];

    renderOverview({ clusters, status: makeStatus('unavailable') });

    expect(screen.getByRole('button', { name: /dev/i })).toBeDisabled();
    expect(screen.getByText(INSTALL_HINT)).toBeInTheDocument();
  });
});
