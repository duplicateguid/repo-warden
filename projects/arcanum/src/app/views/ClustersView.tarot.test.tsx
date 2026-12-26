import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ShellProvider } from '../shell/ShellContext';
import { ClustersView } from './ClustersView';

const EMPTY_LIST = vi.hoisted(() => ({ charts: [], releases: [], drifts: [], pods: [], nodes: [], events: [] }));

vi.mock('../api/client', () => {
  const answer = (value: object) => vi.fn().mockResolvedValue(value);
  return {
    api: {
      getConfig: answer({ cluster_poll_interval: 0 }),
      getGolemClusters: answer({ active: 'dev', clusters: [{ name: 'dev' }] }),
      getClusterHealth: answer({ available: true, nodes: { total: 1, ready: 1 }, pods: { running: 1, pending: 0, failed: 0, total: 1 } }),
      getClusterCharts: answer(EMPTY_LIST),
      getClusterHelmReleases: answer(EMPTY_LIST),
      getClusterDeployDrift: answer(EMPTY_LIST),
      getClusterPodProblems: answer(EMPTY_LIST),
      getClusterNodeResources: answer(EMPTY_LIST),
      getClusterEvents: answer(EMPTY_LIST),
    },
  };
});

describe('ClustersView under the default skin', () => {
  it('fills the overview slot with the Tarot presenter', async () => {
    render(
      <ShellProvider>
        <ClustersView />
      </ShellProvider>,
    );

    expect(await screen.findByText('Active cluster')).toBeInTheDocument();
    expect(await screen.findByText('All pods healthy ✓')).toBeInTheDocument();
  });
});
