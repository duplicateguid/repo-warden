import { render as renderBare, screen, waitFor, within } from '@testing-library/react';
import type { ReactElement } from 'react';
import { MemoryRouter } from 'react-router';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemStatsResponse, GolemStatsSummary } from '../api/client';

const apiMock = vi.hoisted(() => ({ getGolemStats: vi.fn() }));
vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.ledger };
});

import { GOLEM, GOLEM_ACHIEVEMENTS } from '../skins/golemFixture';
import { LAZY_LOAD_TEST_MS, LAZY_LOAD_WAIT } from '../skins/lazyLoadWait';
import { GolemStatsPanel } from './GolemStatsPanel';

const REPO_ID = 'repo-1';

/** The panel links to the Achievements destination, so it needs a router. */
const render = (ui: ReactElement) => renderBare(<MemoryRouter>{ui}</MemoryRouter>);

function summary(overrides: Partial<GolemStatsSummary> = {}): GolemStatsSummary {
  return {
    days: 30,
    runs: 28,
    passRate: 85,
    totalSeconds: 370,
    typicalCommand: 'build pnpm',
    typicalSeconds: 21.6,
    latest: [
      { at: '2026-12-24T10:00:00Z', seconds: 28.2, passed: false },
      { at: '2026-12-24T11:00:00Z', seconds: 14.1, passed: true },
    ],
    longestSeconds: 28.2,
    latestFailed: 1,
    slowest: [{ name: 'Generate SBOM', seconds: 10.4 }],
    failsMost: [{ name: 'Build arcanum', count: 4 }],
    achievements: [
      { id: 'ten-in-a-row', title: 'Ten in a row', description: 'ten passing runs without a failure', earned: false, progress: 0.9, detail: 'best 9' },
      { id: 'quick-fix', title: 'Quick fix', description: 'back to passing within 2 minutes', earned: true, progress: 1 },
    ],
    ...overrides,
  };
}

function respond(response: GolemStatsResponse) {
  apiMock.getGolemStats.mockResolvedValue(response);
}

// The board is a lazy skin presenter, so the first render in each test may have to load it.
describe('GolemStatsPanel', { timeout: LAZY_LOAD_TEST_MS }, () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it('shows the totals, recent runs, steps and how many achievements are earned', async () => {
    respond({ available: true, summary: summary() });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);

    const panel = await screen.findByRole('region', { name: 'Golem stats' }, LAZY_LOAD_WAIT);
    await waitFor(() => expect(within(panel).getByText('28')).toBeInTheDocument(), LAZY_LOAD_WAIT);
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, 30);
    for (const text of ['85%', '21.6s', 'typical build pnpm', '6m 10s', 'longest 28.2s · 1 failed', 'Generate SBOM', '10.4s', '4 times', '1 of 2 earned']) {
      expect(within(panel).getByText(text)).toBeInTheDocument();
    }
    expect(within(panel).queryByText('Ten in a row')).not.toBeInTheDocument();
    expect(within(panel).getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/repo/repo-1?tab=achievements&days=30');
    const bars = within(screen.getByRole('list', { name: 'Latest gol build pnpm runs' })).getAllByRole('listitem');
    expect(bars.map((bar) => bar.getAttribute('aria-label'))).toEqual(['28.2s, failed', '14.1s, passed']);
    expect(bars[0]).toHaveStyle({ height: '100%' });
    expect(bars[1]).toHaveStyle({ height: '50%' });
  });

  it('says nothing about achievements while their aspect is off', async () => {
    respond({ available: true, summary: summary() });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements={false} />);
    await screen.findByText('28', undefined, LAZY_LOAD_WAIT);

    expect(screen.queryByText('1 of 2 earned')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'See all' })).not.toBeInTheDocument();
  });

  it('shows the latest earned achievements from the one load of the stats', async () => {
    const earnedAt = '2026-12-20T10:00:00Z';
    respond({ available: true, summary: summary({ achievements: [{ id: 'quick-fix', title: 'Quick fix', description: 'back', earned: true, progress: 1, earnedAt }] }) });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);

    const recent = await screen.findByRole('region', { name: 'Recent achievements' }, LAZY_LOAD_WAIT);
    expect(within(recent).getByText('Quick fix')).toBeInTheDocument();
    expect(within(recent).queryByRole('link')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/repo/repo-1?tab=achievements&days=30');
    expect(apiMock.getGolemStats).toHaveBeenCalledTimes(1);
  });

  it('asks again when the window changes', async () => {
    respond({ available: true, summary: summary() });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);
    await screen.findByText('28', undefined, LAZY_LOAD_WAIT);

    respond({ available: true, summary: summary({ days: 0, runs: 0 }) });
    await userEvent.click(screen.getByRole('button', { name: 'All' }));

    await waitFor(() => expect(apiMock.getGolemStats).toHaveBeenLastCalledWith(REPO_ID, 0), LAZY_LOAD_WAIT);
    expect(screen.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('link', { name: 'See all' })).toHaveAttribute('href', '/repo/repo-1?tab=achievements&days=0');
    expect(await screen.findByText('No golem runs in the all time.', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });

  it('says nothing failed when no step did', async () => {
    respond({ available: true, summary: summary({ failsMost: [], latestFailed: 0 }) });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);
    expect(await screen.findByText('Nothing failed', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
    expect(screen.getByText('longest 28.2s')).toBeInTheDocument();
  });

  it('says so when golem has saved no runs for the repo', async () => {
    respond({ available: false, summary: summary({ runs: 0 }) });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);
    expect(await screen.findByText(/has not saved any runs/, undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });

  it('says so when the stats cannot be read', async () => {
    apiMock.getGolemStats.mockRejectedValue(new Error('boom'));
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText('Could not read the golem stats.', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });

  it('draws what golem works out, and leaves the badges to the Achievements destination', async () => {
    const packages = Array.from({ length: 6 }, (_, i) => ({ package: `p${i}`, counts: GOLEM.security.counts }));
    respond({
      available: true,
      summary: summary({ achievements: GOLEM_ACHIEVEMENTS }),
      golem: { ...GOLEM, security: { ...GOLEM.security, packages, sizes: [] } },
    });
    const { container } = render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);

    const security = await screen.findByRole('region', { name: 'Security' }, LAZY_LOAD_WAIT);
    expect(within(security).getByText('2 of 4 (50%)')).toBeInTheDocument();
    expect(within(security).getByText('and 1 more')).toBeInTheDocument();
    expect(within(security).getByText('the scans tell no number of packages')).toBeInTheDocument();
    const reliability = screen.getByRole('region', { name: 'Reliability and time' });
    expect(within(reliability).getByRole('list', { name: 'By gol version' })).toBeInTheDocument();
    expect(screen.getByText('2 of 3 earned')).toBeInTheDocument();
    expect(screen.queryByText('Diet')).not.toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
  });

  it('says when there are no scans', async () => {
    respond({ available: true, summary: summary(), golem: { ...GOLEM, security: { ...GOLEM.security, available: false } } });
    render(<GolemStatsPanel repoId={REPO_ID} showAchievements />);
    expect(await screen.findByText(/No security scans saved yet/, undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });
});
