import { render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ClusterDeploys } from './ClusterDeploys';
import type { ClusterDataCache, ClusterHealthResponse, DeployDrift, HelmRelease } from './types';

afterEach(() => {
  vi.restoreAllMocks();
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

function makeRelease(overrides: Partial<HelmRelease> = {}): HelmRelease {
  return {
    name: 'api',
    namespace: 'default',
    revision: '7',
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

describe('ClusterDeploys render states', () => {
  it('renders loading skeletons before deploy data is loaded', () => {
    const { container } = render(<ClusterDeploys cache={makeCache({ loaded: false })} />);

    expect(screen.getByText('Loading deploy data...')).toBeInTheDocument();
    expect(container.querySelectorAll('.animate-pulse')).toHaveLength(5);
  });

  it('renders the kubectl/helm unavailable banner with default text', () => {
    render(
      <ClusterDeploys
        cache={makeCache({
          health: {
            available: false,
            nodes: { ready: 0, total: 0 },
            pods: { running: 0, pending: 0, failed: 0, total: 0 },
          },
        })}
      />,
    );

    expect(screen.getByText('helm not found — install helm for deploy tracking')).toBeInTheDocument();
    expect(screen.queryByText('Recent Releases')).not.toBeInTheDocument();
  });

  it('renders the unavailable banner with backend error text', () => {
    render(
      <ClusterDeploys
        cache={makeCache({
          health: {
            available: false,
            error: 'helm binary missing',
            nodes: { ready: 0, total: 0 },
            pods: { running: 0, pending: 0, failed: 0, total: 0 },
          },
        })}
      />,
    );

    expect(screen.getByText('helm binary missing')).toBeInTheDocument();
  });

  it('renders empty deploy lists when loaded without releases or drifts', () => {
    render(<ClusterDeploys cache={makeCache()} />);

    expect(screen.getByText('Recent Releases')).toBeInTheDocument();
    expect(screen.getByText('No helm releases found')).toBeInTheDocument();
    expect(screen.queryByText(/Stale Deployments/)).not.toBeInTheDocument();
  });

  it('renders stale deploys and recent releases when populated', () => {
    render(
      <ClusterDeploys
        cache={makeCache({
          drifts: [makeDrift()],
          releases: [
            makeRelease(),
            makeRelease({ name: 'worker', status: 'failed', revision: '8', chart: 'worker-2.0.0', app_version: '2.0.0' }),
          ],
        })}
      />,
    );

    expect(screen.getByText('⚠ Stale Deployments — 1 repo')).toBeInTheDocument();
    expect(screen.getByText(/acme-api/)).toBeInTheDocument();
    expect(screen.getByText('Recent Releases')).toBeInTheDocument();
    expect(screen.getByText('api')).toBeInTheDocument();
    expect(screen.getByText('worker')).toBeInTheDocument();
    expect(screen.getByText('rev 8')).toBeInTheDocument();
  });
});
