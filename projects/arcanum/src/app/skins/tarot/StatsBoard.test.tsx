import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import type { GolemStatsSummary } from '../../api/client';
import { MemoryRouter } from 'react-router';
import { GOLEM, GOLEM_ACHIEVEMENTS } from '../golemFixture';
import { renderUnderSkin } from '../primitives/skinFixture';
import { StatsBoard } from './StatsBoard';

vi.mock('../../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const EARNED_TITLE = 'Quick fix';
const HREF = '/achievements?repo=repo-1&days=30';
const OPEN_TITLE = 'Ten in a row';

const SUMMARY: GolemStatsSummary = {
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
    { id: 'ten-in-a-row', title: OPEN_TITLE, description: 'ten passing runs', earned: false, progress: 0.9, detail: 'best 9' },
    { id: 'quick-fix', title: EARNED_TITLE, description: 'back to passing', earned: true, progress: 1 },
    { id: 'plain', title: 'Plain', description: 'no detail', earned: false, progress: 0 },
  ],
};

const renderBoard = (overrides: Partial<GolemStatsSummary> = {}) =>
  renderUnderSkin('tarot', <MemoryRouter><StatsBoard summary={{ ...SUMMARY, ...overrides }} achievementsHref={HREF} /></MemoryRouter>);

const card = (name: string) => screen.getByRole('heading', { name }).closest('.arc-entity') as HTMLElement;

describe('Tarot golem stats board', () => {
  afterEach(() => localStorage.clear());

  it('draws the summary as a card with the run chart in the arch', () => {
    renderBoard();
    const summary = card('Golem runs');
    expect(summary).toHaveClass('arc-paper');
    const arch = within(summary).getByTestId('sigil-arch');
    const bars = within(arch).getAllByRole('listitem');
    expect(bars.map((bar) => bar.getAttribute('aria-label'))).toEqual(['28.2s, failed', '14.1s, passed']);
    for (const text of ['last 30 days', '28', '85%', '21.6s', 'typical build pnpm', '6m 10s', 'gol build pnpm, latest 2', 'longest 28.2s · 1 failed']) {
      expect(within(summary).getByText(text)).toBeInTheDocument();
    }
  });

  it('lists the slow and failing steps in tables', () => {
    renderBoard();
    const slowest = screen.getByRole('table', { name: 'Slowest' });
    expect(within(slowest).getByText('Generate SBOM')).toBeInTheDocument();
    expect(within(slowest).getByText('10.4s')).toBeInTheDocument();
    const fails = screen.getByRole('table', { name: 'Fails most' });
    expect(within(fails).getByText('Build arcanum')).toBeInTheDocument();
    expect(within(fails).getByText('4 times')).toBeInTheDocument();
  });

  it('keeps one line of the achievements, linking to all of them', () => {
    renderBoard();
    expect(screen.getByText('1 of 3 earned')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See all' })).toHaveAttribute('href', HREF);
    expect(screen.queryByText(OPEN_TITLE)).not.toBeInTheDocument();
  });

  it('adds the latest earned achievements once one says when', () => {
    renderBoard({ achievements: [{ ...SUMMARY.achievements[1], earnedAt: '2026-12-20T10:00:00Z' }] });
    const recent = screen.getByRole('region', { name: 'Recent achievements' });
    expect(within(recent).getByText(EARNED_TITLE)).toBeInTheDocument();
    expect(within(recent).queryByRole('link')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'See all' })).toHaveAttribute('href', HREF);
  });

  it('leaves the achievements out when it is told no destination', () => {
    renderUnderSkin('tarot', <StatsBoard summary={SUMMARY} />);
    expect(screen.queryByText('1 of 3 earned')).not.toBeInTheDocument();
    expect(screen.queryByRole('link')).not.toBeInTheDocument();
  });

  it('falls back to a sigil and says nothing failed without recent runs', () => {
    renderBoard({ latest: [], failsMost: [] });
    expect(within(card('Golem runs')).queryByRole('list')).not.toBeInTheDocument();
    expect(within(card('Golem runs')).getByTestId('sigil-arch')).toBeInTheDocument();
    expect(screen.getByText('Nothing failed')).toBeInTheDocument();
  });

  it('keeps the achievements when there are no runs', () => {
    renderBoard({ runs: 0, days: 7 });
    expect(screen.getByText('No golem runs in the last 7 days.')).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Golem runs' })).not.toBeInTheDocument();
    expect(screen.getByText('1 of 3 earned')).toBeInTheDocument();
  });

  it('draws the security and reliability sections from golem', () => {
    renderUnderSkin('tarot', <StatsBoard summary={SUMMARY} golem={GOLEM} />);
    const security = screen.getByRole('region', { name: 'Security' });
    expect(within(security).getByText('2 high, 1 medium, 1 low')).toBeInTheDocument();
    expect(within(security).getByRole('img', { name: 'Open findings after each scan: 3, 2, 4' })).toBeInTheDocument();
    const reliability = screen.getByRole('region', { name: 'Reliability and time' });
    expect(within(reliability).getByText('52s in failed runs')).toBeInTheDocument();
    expect(within(screen.getByRole('table', { name: 'Step share' })).getByText('Build container images')).toBeInTheDocument();
    expect(within(screen.getByRole('table', { name: 'Most vulnerable' })).getByText('web image')).toBeInTheDocument();
  });

  it('says when a list is cut short, and when there are no scans', () => {
    const packages = Array.from({ length: 6 }, (_, i) => ({ package: `p${i}`, counts: GOLEM.security.counts }));
    const { rerender } = renderUnderSkin('tarot', <StatsBoard summary={SUMMARY} golem={{ ...GOLEM, security: { ...GOLEM.security, packages } }} />);
    expect(screen.getByText('and 1 more')).toBeInTheDocument();
    rerender(<StatsBoard summary={SUMMARY} golem={{ ...GOLEM, security: { ...GOLEM.security, available: false } }} />);
    expect(screen.getByText(/No security scans saved yet/)).toBeInTheDocument();
  });

  it('draws no badge of its own', () => {
    const { container } = renderBoard({ achievements: GOLEM_ACHIEVEMENTS });
    expect(screen.getByText('2 of 3 earned')).toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
    expect(screen.queryByRole('list', { name: 'Security' })).not.toBeInTheDocument();
  });

  it('keeps the board it had when golem did not answer', () => {
    const { container } = renderBoard();
    expect(screen.queryByRole('region', { name: 'Security' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Runs' })).not.toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
  });
});
