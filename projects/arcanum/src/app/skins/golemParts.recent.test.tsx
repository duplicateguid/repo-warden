import { render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { GolemAchievement } from '../api/client';
import { ICON } from './golemFixture';
import { RecentAchievements, recentAchievements } from './golemParts';

const NOW = new Date('2026-12-26T12:00:00Z');
const TWO_DAYS_AGO = '2026-12-24T12:00:00Z';

function achievement(id: string, overrides: Partial<GolemAchievement> = {}): GolemAchievement {
  return { id, title: id, description: id, earned: true, progress: 1, earnedAt: TWO_DAYS_AGO, ...overrides };
}

const renderBlock = (achievements: GolemAchievement[], shown = true) =>
  render(<RecentAchievements achievements={achievements} shown={shown} className="" />);

describe('recentAchievements', () => {
  it.each([
    { name: 'none', achievements: [], want: [] },
    { name: 'none with a date', achievements: [achievement('a', { earnedAt: undefined })], want: [] },
    { name: 'a date that cannot be read', achievements: [achievement('a', { earnedAt: 'soon' }), achievement('b', { earnedAt: '' })], want: [] },
    { name: 'one not earned', achievements: [achievement('a', { earned: false })], want: [] },
    { name: 'fewer than three', achievements: [achievement('a')], want: ['a'] },
    {
      name: 'the three newest, newest first',
      achievements: ['2026-12-01', '2026-12-04', '2026-12-02', '2026-12-03'].map((day) => achievement(day, { earnedAt: `${day}T00:00:00Z` })),
      want: ['2026-12-04', '2026-12-03', '2026-12-02'],
    },
    { name: 'ties in the order they came', achievements: [achievement('b'), achievement('a')], want: ['b', 'a'] },
  ])('picks from $name', ({ achievements, want }) => {
    expect(recentAchievements(achievements).map((a) => a.id)).toEqual(want);
  });
});

describe('RecentAchievements', () => {
  beforeEach(() => vi.useFakeTimers({ now: NOW }));
  afterEach(() => vi.useRealTimers());

  it('shows the badge, name, tier and age of each, without a link of its own', () => {
    renderBlock([achievement('Ten in a row', { tier: 'silver', icon: ICON }), achievement('Quick fix')]);
    const block = screen.getByRole('region', { name: 'Recent achievements' });
    const [first, second] = within(block).getAllByRole('listitem');

    expect(first).toHaveTextContent('Ten in a row');
    expect(within(first).getByText('silver')).toBeInTheDocument();
    expect(first.querySelector('img')).toHaveAttribute('src', expect.stringContaining('data:image/svg+xml'));
    expect(second.querySelector('svg')).not.toBeNull();
    const age = within(second).getByText('2d ago');
    expect(age).toHaveAttribute('title', new Date(TWO_DAYS_AGO).toLocaleString());
    expect(age).toHaveAttribute('dateTime', TWO_DAYS_AGO);
    expect(within(block).queryByRole('link')).not.toBeInTheDocument();
  });

  it.each([
    { name: 'the aspect is off', achievements: [achievement('a')], shown: false },
    { name: 'no earned achievement has a date', achievements: [achievement('a', { earnedAt: undefined })], shown: true },
  ])('shows nothing when $name', ({ achievements, shown }) => {
    const { container } = renderBlock(achievements, shown);
    expect(container).toBeEmptyDOMElement();
  });
});
