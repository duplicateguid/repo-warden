import { afterEach, describe, expect, it, vi } from 'vitest';
import { screen, within } from '@testing-library/react';
import type { GolemStatsSummary } from '../../api/client';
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
});
