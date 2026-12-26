import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { ClusterOverviewProps } from '../../components/cluster/ClusterOverview';
import { EMPTY_CACHE, type ClusterDataCache } from '../../components/cluster/types';
import { renderUnderSkin } from '../primitives/skinFixture';
import { ClusterOverview } from './ClusterOverview';

vi.mock('../../api/client', () => ({
  api: { getConfig: vi.fn().mockResolvedValue({}), updateConfig: vi.fn().mockResolvedValue(undefined) },
}));

const CLUSTER = { name: 'prod', kubeContext: 'prod-context', registries: ['reg-a', 'reg-b'] };
const NODE = 'worker-a';
const REPO = 'api-gateway';
const POD = 'api-7d9f';
const PODS = 'Problem Pods';
const EVENTS = 'Warning Events';

const node = (name: string, condition: string) => ({
  name, condition, cpuPct: 40, cpuUsage: '1 core', cpuTotal: '4', memPct: 90, memUsage: '7Gi', memTotal: '8Gi',
});
const pod = (name: string, reason: string) => ({
  name, reason, namespace: 'default', status: 'Waiting', restarts: 3, image: 'reg/team/api:1.2.3', node: NODE, age: '1h',
});
const chart = (chartName: string, chartVersion: string) => ({ chartName, chartVersion, repoName: REPO, repoPath: chartName });

const LIVE: ClusterDataCache = {
  ...EMPTY_CACHE,
  loaded: true,
  health: { available: true, nodes: { total: 1, ready: 1 }, pods: { running: 1, pending: 0, failed: 1, total: 2 } },
  nodeResources: [node(NODE, 'MemoryPressure'), node('worker-b', '')],
  charts: [chart('orders', '1.0.0'), chart('billing', '')],
  problemPods: [pod(POD, 'CrashLoopBackOff'), pod('batch-1', '')],
  events: [{ type: 'Warning', reason: 'BackOff', object: 'pod/api', message: 'restarting', count: 4, firstSeen: '', lastSeen: '', namespace: 'default' }],
};

function show(overrides: Partial<ClusterOverviewProps> = {}) {
  const props: ClusterOverviewProps = {
    cache: LIVE,
    onNavigate: vi.fn(),
    clusters: [CLUSTER, { ...CLUSTER, name: 'dev' }],
    activeCluster: CLUSTER.name,
    activeClusterData: CLUSTER,
    onSwitchCluster: vi.fn(),
    onSwitchContext: vi.fn(),
    running: false,
    ...overrides,
  };
  renderUnderSkin('tarot', <ClusterOverview {...props} />);
  return props;
}

beforeEach(() => localStorage.clear());

describe('Tarot cluster overview', () => {
  it('draws the active cluster and each node as cards', () => {
    show({ status: { state: 'aligned', currentContext: '', expectedContext: '', remedy: '' } });

    expect(screen.getByText('Active cluster')).toBeInTheDocument();
    expect(screen.getAllByText('Node')).toHaveLength(2);
    expect(screen.getByRole('heading', { name: NODE })).toBeInTheDocument();
    expect(screen.getByText('Context: prod-context')).toBeInTheDocument();
    expect(screen.getByText('Registries: reg-a, reg-b')).toBeInTheDocument();
    expect(screen.getByText('Context aligned')).toBeInTheDocument();
    expect(screen.getByText('⚠ MemoryPressure')).toBeInTheDocument();
  });

  it('draws each application as a slip listing its charts', () => {
    show();

    expect(screen.getByText(REPO)).toBeInTheDocument();
    expect(screen.getByText('2 charts')).toBeInTheDocument();
    expect(screen.getByTitle('orders')).toHaveTextContent('orders v1.0.0');
    expect(screen.getByTitle('billing')).toHaveTextContent(/^billing$/);
  });

  it('tables the problem pods and warning events, and links to Health', async () => {
    const { onNavigate } = show();

    const pods = within(screen.getByRole('table', { name: PODS }));
    expect(pods.getByTitle(POD)).toHaveTextContent(`✗ ${POD}`);
    expect(pods.getByTitle('batch-1')).toHaveTextContent('⚠ batch-1');
    expect(pods.getByText('Waiting')).toBeInTheDocument();
    expect(pods.getAllByText('api:1.2.3')).toHaveLength(2);
    expect(within(screen.getByRole('table', { name: EVENTS })).getByText('restarting')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'View in Health' }));
    expect(onNavigate).toHaveBeenCalledWith('health');
  });

  it('says so when nothing is wrong and there are no applications', () => {
    show({ cache: { ...LIVE, problemPods: [], events: [], charts: [] } });

    expect(screen.getByText('All pods healthy ✓')).toBeInTheDocument();
    expect(screen.getByText('No warning events')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'View in Health' })).not.toBeInTheDocument();
    expect(screen.queryByText(REPO)).not.toBeInTheDocument();
  });

  it.each([
    ['loading', { ...EMPTY_CACHE }],
    ['without health data', { ...LIVE, health: null }],
    ['unreachable', { ...LIVE, health: { ...LIVE.health!, available: false, error: 'no kubectl' } }],
  ])('shows only the configured cluster while %s', (_name, cache) => {
    show({ cache });

    expect(screen.getByRole('heading', { name: CLUSTER.name })).toBeInTheDocument();
    expect(screen.queryByText(NODE)).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('leaves out the active card without a cluster', () => {
    show({ activeClusterData: undefined, clusters: [] });

    expect(screen.queryByText('Active cluster')).not.toBeInTheDocument();
  });

  it('switches cluster and context through the callbacks', async () => {
    const drifted = { state: 'drifted' as const, currentContext: 'x', expectedContext: 'y', remedy: '' };
    const { onSwitchCluster, onSwitchContext } = show({ status: drifted });

    await userEvent.click(screen.getByRole('button', { name: /dev/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Switch context' }));
    expect(onSwitchCluster).toHaveBeenCalledWith('dev');
    expect(onSwitchContext).toHaveBeenCalledOnce();
  });

  it('blocks switching and explains when the plugin is missing', () => {
    show({ status: { state: 'unavailable', currentContext: '', expectedContext: '', remedy: '' } });

    expect(screen.getByRole('button', { name: /dev/ })).toBeDisabled();
    expect(screen.getByText('gol plugin install cluster')).toBeInTheDocument();
  });
});
