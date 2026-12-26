import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import type { GolemStatsSummary } from '../../api/client';
import { GOLEM, GOLEM_ACHIEVEMENTS, ICON } from '../golemFixture';
import { renderUnderSkin } from '../primitives/skinFixture';
import { StatsBoard } from './StatsBoard';

vi.mock('../../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const EARNED_TITLE = 'Quick fix';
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
  renderUnderSkin('tarot', <StatsBoard summary={{ ...SUMMARY, ...overrides }} />);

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

  it('draws each achievement as a card with its progress', () => {
    renderBoard();
    expect(within(card(OPEN_TITLE)).getByText('best 9')).toBeInTheDocument();
    expect(within(card(OPEN_TITLE)).queryByText('earned')).not.toBeInTheDocument();
    expect(within(card(EARNED_TITLE)).getByText('earned')).toBeInTheDocument();
    expect(card('Plain').querySelector('.font-mono')).toBeNull();
    expect(card(OPEN_TITLE)).toHaveClass('min-h-0');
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
    expect(screen.getByText(EARNED_TITLE)).toBeInTheDocument();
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

  it('shows a badge as an image from a data URI, grouped and with its tier', () => {
    const { container } = renderBoard({ achievements: GOLEM_ACHIEVEMENTS });
    const badge = card('Ten in a row').querySelector('img');
    expect(badge).toHaveAttribute('src', `data:image/svg+xml;charset=utf-8,${encodeURIComponent(ICON)}`);
    expect(container.querySelector('circle[fill="#c90"]')).toBeNull();
    expect(within(card('Ten in a row')).getByText('earned · bronze')).toBeInTheDocument();
    expect(within(card('Ten in a row')).getByText('best 10')).toBeInTheDocument();
    expect(card('Diet').querySelector('img')).toBeNull();
    expect(card('Diet').querySelector('svg')).not.toBeNull();
    expect(within(screen.getByRole('list', { name: 'Security' })).getByRole('heading', { name: 'Diet' })).toBeInTheDocument();
  });

  it('keeps the board it had when golem did not answer', () => {
    const { container } = renderBoard();
    expect(screen.queryByRole('region', { name: 'Security' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Runs' })).not.toBeInTheDocument();
    expect(container.querySelector('img')).toBeNull();
  });
});
