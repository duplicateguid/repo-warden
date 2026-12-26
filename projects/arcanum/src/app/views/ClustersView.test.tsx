import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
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

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('../components/cluster/ClusterOverview', () => ({
  ClusterOverview: ({ onNavigate }: { onNavigate: (tab: string) => void }) => (
    <section>
      <h2>Overview pane</h2>
      <button onClick={() => onNavigate('health')}>Open health</button>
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
  SessionOutputPane: () => <section>Output pane</section>,
}));

function mockApiResponses() {
  apiMock.getConfig.mockResolvedValue({ cluster_poll_interval: 0 });
  apiMock.getGolemClusters.mockResolvedValue({
    active: 'dev',
    clusters: [{ name: 'dev' }],
    status: { state: 'aligned' },
  });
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

describe('ClustersView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockApiResponses();
  });

  it('renders cluster sections as a controlled tab rail', async () => {
    renderView();

    expect(await screen.findByRole('tablist', { name: 'Cluster sections' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Overview' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tab', { name: 'Deploys' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Health' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Output' })).toBeInTheDocument();
    expect(await screen.findByText('Overview pane')).toBeInTheDocument();
  });

  it('keeps overview programmatic navigation wired to the active tab', async () => {
    const user = userEvent.setup();
    renderView();

    await screen.findByText('Overview pane');
    await user.click(screen.getByRole('button', { name: 'Open health' }));

    expect(screen.getByRole('tab', { name: 'Health' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText('Health pane')).toBeInTheDocument();
    expect(screen.queryByText('Overview pane')).not.toBeInTheDocument();
  });
});
