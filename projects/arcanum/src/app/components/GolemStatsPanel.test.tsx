import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemStatsResponse, GolemStatsSummary } from '../api/client';

const apiMock = vi.hoisted(() => ({ getGolemStats: vi.fn() }));
vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../skins/useSkin', async () => {
  const { SKINS } = await import('../skins/registry');
  return { useSkin: () => SKINS.ledger };
});

import { LAZY_LOAD_TEST_MS, LAZY_LOAD_WAIT } from '../skins/lazyLoadWait';
import { GolemStatsPanel } from './GolemStatsPanel';

const REPO_ID = 'repo-1';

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

  it('shows the totals, recent runs, steps and achievements', async () => {
    respond({ available: true, summary: summary() });
    render(<GolemStatsPanel repoId={REPO_ID} />);

    const panel = await screen.findByRole('region', { name: 'Golem stats' }, LAZY_LOAD_WAIT);
    await waitFor(() => expect(within(panel).getByText('28')).toBeInTheDocument(), LAZY_LOAD_WAIT);
    expect(apiMock.getGolemStats).toHaveBeenCalledWith(REPO_ID, 30);
    for (const text of ['85%', '21.6s', 'typical build pnpm', '6m 10s', 'longest 28.2s · 1 failed', 'Generate SBOM', '10.4s', '4 times', 'best 9', 'earned']) {
      expect(within(panel).getByText(text)).toBeInTheDocument();
    }
    const bars = within(screen.getByRole('list', { name: 'Latest gol build pnpm runs' })).getAllByRole('listitem');
    expect(bars.map((bar) => bar.getAttribute('aria-label'))).toEqual(['28.2s, failed', '14.1s, passed']);
    expect(bars[0]).toHaveStyle({ height: '100%' });
    expect(bars[1]).toHaveStyle({ height: '50%' });
  });

  it('asks again when the window changes', async () => {
    respond({ available: true, summary: summary() });
    render(<GolemStatsPanel repoId={REPO_ID} />);
    await screen.findByText('28', undefined, LAZY_LOAD_WAIT);

    respond({ available: true, summary: summary({ days: 0, runs: 0 }) });
    await userEvent.click(screen.getByRole('button', { name: 'All' }));

    await waitFor(() => expect(apiMock.getGolemStats).toHaveBeenLastCalledWith(REPO_ID, 0), LAZY_LOAD_WAIT);
    expect(screen.getByRole('button', { name: 'All' })).toHaveAttribute('aria-pressed', 'true');
    expect(await screen.findByText('No golem runs in the all time.', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });

  it('says nothing failed when no step did', async () => {
    respond({ available: true, summary: summary({ failsMost: [], latestFailed: 0 }) });
    render(<GolemStatsPanel repoId={REPO_ID} />);
    expect(await screen.findByText('Nothing failed', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
    expect(screen.getByText('longest 28.2s')).toBeInTheDocument();
  });

  it('says so when golem has saved no runs for the repo', async () => {
    respond({ available: false, summary: summary({ runs: 0 }) });
    render(<GolemStatsPanel repoId={REPO_ID} />);
    expect(await screen.findByText(/has not saved any runs/, undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });

  it('says so when the stats cannot be read', async () => {
    apiMock.getGolemStats.mockRejectedValue(new Error('boom'));
    render(<GolemStatsPanel repoId={REPO_ID} />);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText('Could not read the golem stats.', undefined, LAZY_LOAD_WAIT)).toBeInTheDocument();
  });
});
