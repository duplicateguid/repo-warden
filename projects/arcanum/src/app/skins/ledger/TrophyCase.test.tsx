import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import type { GolemAchievement, GolemTier } from '../../api/client';
import { GOLEM_ACHIEVEMENTS, ICON } from '../golemFixture';
import { TrophyCase } from './TrophyCase';

const TIERS: GolemTier[] = ['bronze', 'silver', 'gold'];
const FULL: GolemAchievement[] = [
  { id: 'ten', title: 'Ten in a row', description: 'ten passes', earned: true, progress: 0.84, detail: 'best 21', group: 'runs', tier: 'bronze', tiers: TIERS, icon: ICON, earnedAt: '2026-01-02T00:00:00Z' },
  { id: 'owl', title: 'Night owl', description: 'a late run', earned: true, progress: 1, detail: 'earned once', group: 'runs', earnedAt: '2026-02-02T00:00:00Z' },
  { id: 'first', title: 'First try', description: 'passes first', earned: true, progress: 1, detail: 'best 20', group: 'runs', tier: 'gold', tiers: TIERS },
  { id: 'diet', title: 'Diet', description: 'fewer packages', earned: false, progress: 0.5, detail: '10%', group: 'security' },
  { id: 'watch', title: 'Watchful', description: 'scans daily', earned: false, progress: 0, group: 'security' },
];
/** What Arcanum says without golem's plugin: no groups, tiers, icons or dates. */
const OWN: GolemAchievement[] = [
  { id: 'ten-in-a-row', title: 'Ten in a row', description: 'ten passing runs', earned: false, progress: 0.9, detail: 'best 9' },
  { id: 'quick-fix', title: 'Quick fix', description: 'back to passing', earned: true, progress: 1 },
];

function Stateful({ achievements, compact, initial = null }: Readonly<{ achievements: GolemAchievement[]; compact?: boolean; initial?: string | null }>) {
  const [selected, select] = useState<string | null>(initial);
  return <TrophyCase achievements={achievements} selected={selected} onSelect={select} compact={compact} />;
}

const detail = () => screen.getByRole('complementary');
const inGrid = (grid: string, name: RegExp) => within(screen.getByRole('list', { name: grid })).getByRole('button', { name });
const card = (name: string) => screen.queryByRole('region', { name });

describe('TrophyCase', () => {
  it('has a ring, the tiers held, the latest and the closest', () => {
    render(<Stateful achievements={FULL} />);

    expect(screen.getByRole('img', { name: '3 of 5 earned, 60%' })).toBeInTheDocument();
    expect(within(screen.getByRole('list', { name: 'Tiers held' })).getAllByRole('listitem').map((li) => li.textContent))
      .toEqual(['1 gold', '0 silver', '1 bronze']);
    const latest = within(card('Latest')!).getAllByRole('button');
    expect(latest.map((button) => button.textContent)).toEqual([expect.stringContaining('Night owl'), expect.stringContaining('Ten in a row')]);
    expect(within(card('Almost there')!).getAllByRole('button').map((button) => button.textContent))
      .toEqual(['Ten in a rowbest 21', 'Diet10%']);
  });

  it('draws a badge per achievement by group, the plugin badge as an image only', () => {
    const { container } = render(<Stateful achievements={FULL} />);

    expect(screen.getAllByRole('heading', { level: 3 }).map((h) => h.textContent)).toEqual(expect.arrayContaining(['Runs', 'Security']));
    expect(within(screen.getByRole('list', { name: 'Runs' })).getAllByRole('button')).toHaveLength(3);
    expect(screen.getByText('0 of 2 earned')).toBeInTheDocument();
    expect(inGrid('Runs', /Ten in a row ?Bronze/).querySelector('img')).toHaveAttribute('src', `data:image/svg+xml;charset=utf-8,${encodeURIComponent(ICON)}`);
    expect(inGrid('Security', /Watchful ?Locked/)).toBeInTheDocument();
    expect(inGrid('Security', /Diet ?50%/)).toBeInTheDocument();
    expect(container.querySelector('circle[fill="#c90"]')).toBeNull();
  });

  it('shows the first badge until one is picked, by click or keyboard', async () => {
    render(<Stateful achievements={FULL} />);
    expect(detail()).toHaveAccessibleName('About Ten in a row');
    expect(inGrid('Runs', /Ten in a row/)).toHaveAttribute('aria-pressed', 'true');
    expect(within(detail()).getByText('Progress to next tier')).toBeInTheDocument();
    expect(within(detail()).getByText('best 21')).toBeInTheDocument();
    expect(within(detail()).getByText(/Bronze earned/)).toBeInTheDocument();
    expect(within(within(detail()).getByRole('list', { name: 'Tiers' })).getAllByText('to go')).toHaveLength(2);

    await userEvent.click(inGrid('Security', /Diet/));
    expect(detail()).toHaveAccessibleName('About Diet');
    expect(within(detail()).getByText('Not earned yet.')).toBeInTheDocument();
    expect(within(detail()).getByText('Progress')).toBeInTheDocument();
    expect(within(detail()).getByRole('list', { name: 'Goal' })).toHaveTextContent('Earn it once');

    inGrid('Runs', /First try/).focus();
    await userEvent.keyboard('{Enter}');
    expect(detail()).toHaveAccessibleName('About First try');
    expect(within(detail()).getByText('Top tier reached · best 20')).toBeInTheDocument();
    expect(within(detail()).queryByText(/earned \d|Gold earned/)).not.toBeInTheDocument();
  });

  it('picks from the latest and the closest', async () => {
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    render(<Stateful achievements={FULL} />);
    expect(scroll).not.toHaveBeenCalled();

    await userEvent.click(within(card('Latest')!).getByRole('button', { name: /Night owl/ }));
    expect(detail()).toHaveAccessibleName('About Night owl');
    await userEvent.click(within(card('Almost there')!).getByRole('button', { name: /Diet/ }));
    expect(detail()).toHaveAccessibleName('About Diet');
    expect(scroll).toHaveBeenCalledWith({ block: 'nearest' });
    delete (Element.prototype as Partial<Element>).scrollIntoView;
  });

  it.each([
    ['Earned 3', ['Ten in a row', 'Night owl', 'First try']],
    ['In progress 1', ['Diet']],
    ['Locked 1', ['Watchful']],
    ['All 5', ['Ten in a row', 'Night owl', 'First try', 'Diet', 'Watchful']],
  ])('filters to %s', async (filter, titles) => {
    render(<Stateful achievements={FULL} />);
    await userEvent.click(within(screen.getByRole('group', { name: 'Show' })).getByRole('button', { name: filter }));

    const shown = ['Runs', 'Security'].flatMap((name) => {
      const list = screen.queryByRole('list', { name });
      return list ? within(list).getAllByRole('button') : [];
    });
    expect(shown).toHaveLength(titles.length);
    titles.forEach((title, index) => expect(shown[index]).toHaveTextContent(title));
  });

  it('says so when a filter matches nothing', async () => {
    render(<Stateful achievements={OWN} />);
    await userEvent.click(screen.getByRole('button', { name: 'Locked 0' }));
    expect(screen.getByText('No achievements match this filter.')).toBeInTheDocument();
  });

  it('looks right with the ones Arcanum works out', () => {
    render(<Stateful achievements={OWN} />);

    expect(screen.getByRole('img', { name: '1 of 2 earned, 50%' })).toBeInTheDocument();
    expect(card('Latest')).not.toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'Tiers held' })).not.toBeInTheDocument();
    expect(card('Almost there')).toBeInTheDocument();
    expect(within(screen.getByRole('list', { name: 'Achievements' })).getAllByRole('button')).toHaveLength(2);
  });

  it.each([
    ['nothing earned', [FULL[4]], '0 of 1 earned, 0%'],
    ['everything earned', [FULL[2]], '1 of 1 earned, 100%'],
    ['nothing at all', [], '0 of 0 earned, 0%'],
  ])('copes with %s', (_, achievements, ring) => {
    render(<Stateful achievements={achievements} />);
    expect(screen.getByRole('img', { name: ring })).toBeInTheDocument();
    expect(card('Latest')).not.toBeInTheDocument();
    expect(card('Almost there')).not.toBeInTheDocument();
  });

  it('ignores a badge the address names that there is not', () => {
    render(<Stateful achievements={GOLEM_ACHIEVEMENTS} initial="gone" />);
    expect(detail()).toHaveAccessibleName('About Ten in a row');
  });

  describe('compact', () => {
    it('has the earned, those on the way and the rest behind a button', async () => {
      render(<Stateful achievements={FULL} compact />);

      expect(screen.getByText(/of 5 earned in this repository/)).toBeInTheDocument();
      expect(within(screen.getByRole('list', { name: 'Earned' })).getAllByRole('button')).toHaveLength(3);
      expect(within(card('In progress')!).getAllByRole('button').map((b) => b.textContent))
        .toEqual([expect.stringContaining('Ten in a row · Silver'), expect.stringContaining('Diet')]);
      expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
      expect(screen.queryByRole('button', { name: /Watchful/ })).not.toBeInTheDocument();

      await userEvent.click(screen.getByRole('button', { name: 'Show 1 not started' }));
      await userEvent.click(inGrid('Not started', /Watchful/));
      expect(detail()).toHaveAccessibleName('About Watchful');
      await userEvent.click(screen.getByRole('button', { name: 'Hide 1 not started' }));
      expect(screen.queryByRole('list', { name: 'Not started' })).not.toBeInTheDocument();
    });

    it('shows the detail of the badge picked and puts it away again', async () => {
      render(<Stateful achievements={FULL} compact />);
      const row = () => within(card('In progress')!).getByRole('button', { name: /Diet/ });

      await userEvent.click(row());
      expect(detail()).toHaveAccessibleName('About Diet');
      expect(row()).toHaveAttribute('aria-pressed', 'true');
      await userEvent.click(row());
      expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
    });

    it('says when nothing is earned, and offers nothing that is not there', () => {
      render(<Stateful achievements={[{ ...FULL[2], earned: false, progress: 0, tier: undefined }]} compact />);
      expect(screen.getByText('Nothing earned yet.')).toBeInTheDocument();
      expect(card('In progress')).not.toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Show 1 not started' })).toBeInTheDocument();
    });

    it('has no button when all are earned', () => {
      render(<Stateful achievements={[FULL[2]]} compact />);
      expect(screen.queryByRole('button', { name: /not started/ })).not.toBeInTheDocument();
    });
  });
});
