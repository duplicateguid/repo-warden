import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HeartPulse, LayoutDashboard } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { SecondaryNavItem } from '../../shell/SecondaryRail';
import { SecondaryRail } from './SecondaryRail';

const items: SecondaryNavItem[] = [
  { id: 'overview', label: 'Overview', icon: LayoutDashboard },
  { id: 'health', label: 'Health', icon: HeartPulse, accent: 'var(--arc-accent-green)' },
];

function renderRail() {
  return render(
    <Tabs defaultValue="overview" orientation="vertical">
      <SecondaryRail items={items} aria-label="Sections" />
      {items.map((item) => (
        <TabsContent key={item.id} value={item.id}>
          {item.label} panel
        </TabsContent>
      ))}
    </Tabs>,
  );
}

const tab = (name: string) => screen.getByRole('tab', { name });
const stripOf = (name: string) => tab(name).querySelector<HTMLElement>('[data-rail-strip]')!;

describe('Tarot SecondaryRail', () => {
  it('renders one named paper strip per item', () => {
    renderRail();
    expect(screen.getByRole('tablist', { name: 'Sections' })).toBeInTheDocument();
    for (const item of items) {
      expect(tab(item.label)).toHaveAttribute('title', item.label);
      expect(tab(item.label)).toHaveAttribute('data-rail-item', item.id);
      expect(stripOf(item.label)).toHaveClass('arc-paper', 'arc-rail-strip', 'text-[var(--arc-text-primary)]');
      expect(screen.getByText(item.label)).toHaveClass('hidden', 'lg:inline');
    }
  });

  it('sets the accent on the paper, defaulting to cyan', () => {
    renderRail();
    expect(stripOf('Health').style.getPropertyValue('--rail-accent')).toBe('var(--arc-accent-green)');
    expect(stripOf('Overview').style.getPropertyValue('--rail-accent')).toBe('var(--arc-accent-cyan)');
  });

  it('switches section by click and by arrow key', async () => {
    const user = userEvent.setup();
    renderRail();
    await user.click(tab('Health'));
    expect(tab('Health')).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText('Health panel')).toBeInTheDocument();
    await user.keyboard('{ArrowUp}');
    expect(tab('Overview')).toHaveFocus();
    expect(tab('Overview')).toHaveAttribute('aria-selected', 'true');
  });
});
