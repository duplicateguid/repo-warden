import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  HelmTimeline,
  HeroBanner,
  KubectlMissingBanner,
  NodeResourceBar,
  ProblemPodCard,
  StaleDeploys,
  Triptych,
  TriptychSkeleton,
  WarningEventsFeed,
  YourApps,
} from './ClusterWidgets';
import type {
  ChartMapping,
  ClusterHealthResponse,
  DeployDrift,
  HelmRelease,
  NodeResource,
  ProblemPod,
  WarningEvent,
} from './types';

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

function makeHealth(overrides: Partial<ClusterHealthResponse> = {}): ClusterHealthResponse {
  return {
    available: true,
    nodes: { total: 3, ready: 3 },
    pods: { running: 10, pending: 0, failed: 0, total: 10 },
    ...overrides,
  };
}

function makePod(overrides: Partial<ProblemPod> = {}): ProblemPod {
  return {
    name: 'api-7d9f',
    namespace: 'default',
    status: 'Waiting',
    reason: 'CrashLoopBackOff',
    restarts: 4,
    image: 'registry.local/team/api:1.2.3',
    node: 'node-a',
    age: '5m',
    ...overrides,
  };
}

function makeNode(overrides: Partial<NodeResource> = {}): NodeResource {
  return {
    name: 'worker-a',
    cpuUsage: '1200m',
    cpuTotal: '2',
    cpuPct: 50,
    memUsage: '2Gi',
    memTotal: '4Gi',
    memPct: 50,
    condition: '',
    ...overrides,
  };
}

function makeEvent(overrides: Partial<WarningEvent> = {}): WarningEvent {
  return {
    type: 'Warning',
    reason: 'BackOff',
    object: 'pod/api',
    message: 'Back-off restarting failed container',
    count: 2,
    firstSeen: new Date().toISOString(),
    lastSeen: new Date().toISOString(),
    namespace: 'default',
    ...overrides,
  };
}

function makeRelease(overrides: Partial<HelmRelease> = {}): HelmRelease {
  return {
    name: 'api',
    namespace: 'default',
    revision: '3',
    updated: new Date().toISOString(),
    status: 'deployed',
    chart: 'api-1.2.3',
    app_version: '1.2.3',
    ...overrides,
  };
}

function makeDrift(overrides: Partial<DeployDrift> = {}): DeployDrift {
  return {
    chartName: 'api',
    repoName: 'acme-api',
    deployedVersion: '1.0.0',
    repoVersion: '1.1.0',
    ...overrides,
  };
}

describe('ClusterWidgets branch coverage', () => {
  it.each([
    {
      health: makeHealth({ available: false }),
      message: 'Cluster data unavailable',
    },
    {
      health: makeHealth({ pods: { running: 9, pending: 1, failed: 0, total: 10 } }),
      message: '1 pod pending',
    },
    {
      health: makeHealth({ pods: { running: 8, pending: 2, failed: 0, total: 10 } }),
      message: '2 pods pending',
    },
    {
      health: makeHealth({ nodes: { ready: 2, total: 3 } }),
      message: '1 node not ready',
    },
    {
      health: makeHealth({ nodes: { ready: 1, total: 3 } }),
      message: '2 nodes not ready',
    },
    {
      health: makeHealth({
        nodes: { ready: 1, total: 3 },
        pods: { running: 7, pending: 0, failed: 2, total: 9 },
      }),
      message: '2 pods failing, 2 nodes not ready',
    },
  ])('renders HeroBanner message "$message"', async ({ health, message }) => {
    const onNavigate = vi.fn();
    render(<HeroBanner health={health} onNavigate={onNavigate} />);

    expect(screen.getByText(message)).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button'));
    expect(onNavigate).toHaveBeenCalledWith('health');
  });

  it.each([
    {
      deploys: undefined,
      expectedDeployText: '—',
      unexpectedDeployText: '✓ all ok',
    },
    {
      deploys: { today: 3, failed: 0 },
      expectedDeployText: '✓ all ok',
      unexpectedDeployText: '✗ 1 failed',
    },
    {
      deploys: { today: 4, failed: 1 },
      expectedDeployText: '✗ 1 failed',
      unexpectedDeployText: '—',
    },
  ])('renders Triptych deploy summary branches', ({ deploys, expectedDeployText, unexpectedDeployText }) => {
    render(
      <Triptych
        health={makeHealth({
          nodes: { ready: 1, total: 2 },
          pods: { running: 2, pending: 1, failed: 1, total: 4 },
        })}
        deploys={deploys}
      />,
    );

    expect(screen.getByText('1/2')).toBeInTheDocument();
    expect(screen.getByText('1 pending · 1 failed')).toBeInTheDocument();
    expect(screen.getByText(expectedDeployText)).toBeInTheDocument();
    expect(screen.queryByText(unexpectedDeployText)).not.toBeInTheDocument();
  });

  it('renders Triptych with zero totals and the skeleton placeholders', () => {
    const { rerender, container } = render(
      <Triptych
        health={makeHealth({
          nodes: { ready: 0, total: 0 },
          pods: { running: 0, pending: 0, failed: 0, total: 0 },
        })}
      />,
    );

    expect(screen.getByText('0/0')).toBeInTheDocument();
    expect(screen.queryByText(/pending/)).not.toBeInTheDocument();

    rerender(<TriptychSkeleton />);
    expect(container.querySelectorAll('.animate-pulse')).toHaveLength(6);
  });

  it('renders KubectlMissingBanner with default and custom messages', () => {
    const { rerender } = render(<KubectlMissingBanner />);
    expect(screen.getByText('kubectl not found — install kubectl for cluster health data')).toBeInTheDocument();

    rerender(<KubectlMissingBanner message="helm missing" />);
    expect(screen.getByText('helm missing')).toBeInTheDocument();
  });

  it('groups YourApps by repo and expands chart details', async () => {
    const charts: ChartMapping[] = [
      { chartName: 'api', chartVersion: '1.2.3', repoPath: 'helm-charts/api', repoName: 'acme' },
      { chartName: 'worker', chartVersion: '', repoPath: 'helm-charts/worker', repoName: 'acme' },
      { chartName: 'ui', chartVersion: '4.5.6', repoPath: 'helm-charts/ui', repoName: 'arcanum' },
    ];
    const { rerender } = render(<YourApps charts={[]} />);
    expect(screen.queryByText('Your Apps')).not.toBeInTheDocument();

    rerender(<YourApps charts={charts} />);
    expect(screen.getByText('acme')).toBeInTheDocument();
    expect(screen.getByText('2 charts')).toBeInTheDocument();
    expect(screen.getByText(/arcanum/)).toBeInTheDocument();
    expect(screen.getByText('1 chart')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /acme/i }));
    expect(screen.getByText('api')).toBeInTheDocument();
    expect(screen.getByText('v1.2.3')).toBeInTheDocument();
    expect(screen.getByText('worker')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /acme/i }));
    expect(screen.queryByText('api')).not.toBeInTheDocument();
  });

  it('renders ProblemPodCard action and detail branches', async () => {
    const onAction = vi.fn();
    render(<ProblemPodCard pod={makePod()} onAction={onAction} />);

    expect(screen.getByText('api-7d9f')).toBeInTheDocument();
    expect(screen.getByText('Restarts:')).toBeInTheDocument();
    expect(screen.getByText('api:1.2.3')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'View Logs' }));
    await userEvent.click(screen.getByRole('button', { name: 'Describe' }));
    await userEvent.click(screen.getByRole('button', { name: 'Delete Pod' }));

    expect(onAction).toHaveBeenNthCalledWith(1, 'logs', expect.objectContaining({ name: 'api-7d9f' }));
    expect(onAction).toHaveBeenNthCalledWith(2, 'describe', expect.objectContaining({ name: 'api-7d9f' }));
    expect(onAction).toHaveBeenNthCalledWith(3, 'delete', expect.objectContaining({ name: 'api-7d9f' }));
  });

  it('renders non-critical ProblemPodCard without optional fields', () => {
    render(<ProblemPodCard pod={makePod({ reason: 'ImagePullBackOff', restarts: 0, image: '' })} />);

    expect(screen.getByText('ImagePullBackOff')).toBeInTheDocument();
    expect(screen.queryByText('Restarts:')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete Pod' })).not.toBeInTheDocument();
  });

  it('renders NodeResourceBar threshold and condition branches', () => {
    const { rerender } = render(<NodeResourceBar node={makeNode({ cpuPct: 59, memPct: 60 })} />);
    expect(screen.getByText('worker-a')).toBeInTheDocument();
    expect(screen.getByText('59%')).toBeInTheDocument();
    expect(screen.getByText('60%')).toBeInTheDocument();

    rerender(<NodeResourceBar node={makeNode({ cpuPct: 85, memPct: 101, condition: 'DiskPressure' })} />);
    expect(screen.getByText('⚠ DiskPressure')).toBeInTheDocument();
    expect(screen.getByText('85%')).toBeInTheDocument();
    expect(screen.getByText('101%')).toBeInTheDocument();
  });

  // `usage` was accepted from every caller and never rendered: the raw figure
  // ("1200m of 4") existed only in the props. The bar itself is decorative --
  // label and percentage are already text -- so the figure is what has to reach
  // assistive tech, and a bar with no accessible role must not swallow it.
  it('exposes the raw resource usage that the bar cannot convey', () => {
    const { container } = render(<NodeResourceBar node={makeNode({ cpuUsage: '1200m', memUsage: '3Gi' })} />);

    expect(screen.getByText('1200m')).toBeInTheDocument();
    expect(screen.getByText('3Gi')).toBeInTheDocument();
    expect(container.querySelector('[role="progressbar"]')).toBeNull();
    expect(container.querySelector('[role="img"]')).toBeNull();
  });

  it('renders WarningEventsFeed empty, recent, older, and age branches', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-06-30T21:00:00Z'));
    const recentNow = makeEvent({ object: 'pod/now', reason: 'FailedMount', lastSeen: '2026-06-30T20:59:40Z' });
    const recentMinutes = makeEvent({ object: 'pod/minutes', reason: 'BackOff', lastSeen: '2026-06-30T20:55:00Z' });
    const oldHours = makeEvent({ object: 'pod/hours', reason: 'Unhealthy', lastSeen: '2026-06-30T19:00:00Z' });
    const oldDays = makeEvent({ object: 'pod/days', reason: 'Failed', lastSeen: '2026-06-28T21:00:00Z' });
    const { rerender } = render(<WarningEventsFeed events={[]} />);

    expect(screen.getByText('No warning events')).toBeInTheDocument();

    rerender(<WarningEventsFeed events={[recentNow, recentMinutes, oldHours, oldDays]} />);
    expect(screen.getByText('<1m')).toBeInTheDocument();
    expect(screen.getByText('5m')).toBeInTheDocument();
    expect(screen.getByText('pod/now FailedMount')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '▸ 2 older events' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '▸ 2 older events' }));
    expect(screen.getByText('2h')).toBeInTheDocument();
    expect(screen.getByText('2d')).toBeInTheDocument();
  });

  it('renders HelmTimeline empty and populated release branches', () => {
    const releases = [
      makeRelease({ name: 'api', status: 'deployed', revision: '1' }),
      makeRelease({ name: 'worker', status: 'failed', revision: '2', app_version: '2.0.0' }),
    ];
    const { rerender } = render(<HelmTimeline releases={[]} />);
    expect(screen.getByText('No helm releases found')).toBeInTheDocument();

    rerender(<HelmTimeline releases={releases} />);
    expect(screen.getByText('api')).toBeInTheDocument();
    expect(screen.getByText('worker')).toBeInTheDocument();
    expect(screen.getByText('rev 2')).toBeInTheDocument();
    expect(screen.getByText('2.0.0')).toBeInTheDocument();
  });

  it('limits HelmTimeline to the newest twenty releases', () => {
    const releases = Array.from({ length: 21 }, (_, index) => makeRelease({
      name: `release-${index}`,
      revision: String(index),
    }));

    render(<HelmTimeline releases={releases} />);

    expect(screen.getByText('release-0')).toBeInTheDocument();
    expect(screen.getByText('release-19')).toBeInTheDocument();
    expect(screen.queryByText('release-20')).not.toBeInTheDocument();
  });

  it('renders StaleDeploys empty, singular, and plural branches', () => {
    const { rerender, container } = render(<StaleDeploys drifts={[]} />);
    expect(container).toBeEmptyDOMElement();

    rerender(<StaleDeploys drifts={[makeDrift()]} />);
    expect(screen.getByText('⚠ Stale Deployments — 1 repo')).toBeInTheDocument();
    expect(screen.getByText(/acme-api/)).toBeInTheDocument();
    expect(screen.getByText('1.0.0')).toBeInTheDocument();
    expect(screen.getByText('1.1.0')).toBeInTheDocument();

    rerender(<StaleDeploys drifts={[makeDrift(), makeDrift({ chartName: 'ui', repoName: 'arcanum' })]} />);
    expect(screen.getByText('⚠ Stale Deployments — 2 repos')).toBeInTheDocument();
    expect(screen.getByText(/arcanum/)).toBeInTheDocument();
  });

  it('keeps callbacks optional for click-only widgets', () => {
    render(<ProblemPodCard pod={makePod()} />);

    fireEvent.click(screen.getByRole('button', { name: 'View Logs' }));
    expect(screen.getByText('api-7d9f')).toBeInTheDocument();
  });
});
