import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import type { RefreshStatus } from '../../api/client';
import { DeckSummary, nextRefreshText } from './DeckSummary';

const NOW = new Date('2026-06-27T12:00:00.000Z');
const INTERVAL = 15;

const minutesAgo = (minutes: number) => new Date(NOW.getTime() - minutes * 60_000).toISOString();
const status = (overrides: Partial<RefreshStatus> = {}): RefreshStatus => ({
  enabled: true,
  running: false,
  interval: INTERVAL,
  lastRefreshed: minutesAgo(5),
  ...overrides,
});

describe('nextRefreshText', () => {
  it.each<[string, RefreshStatus | null, string | undefined]>([
    ['no status', null, undefined],
    ['disabled', status({ enabled: false }), undefined],
    ['running', status({ running: true }), 'Refreshing now'],
    ['never refreshed', status({ lastRefreshed: undefined }), 'Awaiting first refresh'],
    ['pending', status(), 'Next refresh in 10m'],
    ['part of a minute left', status({ lastRefreshed: minutesAgo(14.5) }), 'Next refresh in 1m'],
    ['exactly due', status({ lastRefreshed: minutesAgo(INTERVAL) }), 'Next refresh due'],
    ['overdue', status({ lastRefreshed: minutesAgo(60) }), 'Next refresh due'],
  ])('%s', (_case, value, want) => {
    expect(nextRefreshText(value, NOW.getTime())).toBe(want);
  });
});

describe('DeckSummary', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
  });

  afterEach(() => vi.useRealTimers());

  it.each([
    [1, 'Repository'],
    [11, 'Repositories'],
    [0, 'Repositories'],
  ])('counts %s as %s', (repositoryCount, noun) => {
    render(<DeckSummary repositoryCount={repositoryCount} pinnedCount={3} refreshStatus={status()} />);
    const deck = screen.getByRole('complementary', { name: 'Deck summary' });
    expect(deck).toHaveTextContent(`${repositoryCount}${noun}`);
    expect(deck).toHaveTextContent('3Pinned');
    expect(deck).toHaveTextContent('Next refresh in 10m');
    expect(screen.getAllByTestId('deck-back')).toHaveLength(2);
  });

  it('says nothing about refreshing when it is off', () => {
    render(<DeckSummary repositoryCount={2} pinnedCount={0} refreshStatus={null} />);
    expect(screen.queryByText(/refresh/i)).not.toBeInTheDocument();
  });
});
