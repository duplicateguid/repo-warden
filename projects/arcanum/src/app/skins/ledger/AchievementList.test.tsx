import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { GolemAchievement } from '../../api/client';
import { GOLEM_ACHIEVEMENTS, ICON } from '../golemFixture';
import { AchievementList } from './AchievementList';

const OWN: GolemAchievement[] = [
  { id: 'ten-in-a-row', title: 'Ten in a row', description: 'ten passing runs', earned: false, progress: 0.9, detail: 'best 9' },
  { id: 'quick-fix', title: 'Quick fix', description: 'back to passing', earned: true, progress: 1 },
];

const row = (title: string) => screen.getByText(title).closest('li') as HTMLElement;

describe('AchievementList', () => {
  it('draws a row per achievement with badge, tier and progress, grouped', () => {
    const { container } = render(<AchievementList achievements={GOLEM_ACHIEVEMENTS} />);

    const runs = screen.getByRole('list', { name: 'Runs' });
    expect(within(runs).getAllByRole('listitem')).toHaveLength(2);
    expect(within(screen.getByRole('list', { name: 'Security' })).getByText('Diet')).toBeInTheDocument();
    expect(screen.getAllByRole('heading').map((heading) => heading.textContent)).toEqual(['Runs', 'Security']);

    const ten = row('Ten in a row');
    expect(ten.querySelector('img')).toHaveAttribute('src', `data:image/svg+xml;charset=utf-8,${encodeURIComponent(ICON)}`);
    for (const text of ['ten passes', 'earned · bronze', 'best 10']) {
      expect(within(ten).getByText(text)).toBeInTheDocument();
    }
    // A badge is only ever an image: its markup never joins the page.
    expect(container.querySelector('circle[fill="#c90"]')).toBeNull();
    expect(row('Diet').querySelector('img')).toBeNull();
    expect(within(row('Diet')).getByText('10%')).toBeInTheDocument();
  });

  it('draws the ones Arcanum works out as one list, with a star each', () => {
    render(<AchievementList achievements={OWN} />);

    expect(screen.queryByRole('heading')).not.toBeInTheDocument();
    expect(screen.getAllByRole('listitem')).toHaveLength(2);
    for (const title of ['Ten in a row', 'Quick fix']) {
      expect(row(title).querySelector('img')).toBeNull();
      expect(row(title).querySelector('svg')).not.toBeNull();
    }
    expect(within(row('Quick fix')).getByText('earned')).toBeInTheDocument();
    expect(within(row('Ten in a row')).getByText('best 9')).toBeInTheDocument();
  });

  it('draws nothing for no achievements', () => {
    render(<AchievementList achievements={[]} />);
    expect(screen.queryByRole('listitem')).not.toBeInTheDocument();
  });
});
