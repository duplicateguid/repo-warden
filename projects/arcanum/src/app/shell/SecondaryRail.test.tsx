import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { LayoutDashboard, HeartPulse, Terminal } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import { SecondaryRail, type SecondaryNavItem } from './SecondaryRail';

const items: SecondaryNavItem[] = [
  { id: 'overview', label: 'Overview', icon: LayoutDashboard },
  { id: 'health', label: 'Health', icon: HeartPulse, accent: 'var(--arc-accent-green)' },
  { id: 'output', label: 'Output', icon: Terminal },
];

function renderRail(defaultValue = 'overview', railItems = items) {
  return render(
    <Tabs defaultValue={defaultValue} orientation="vertical" className="flex flex-row">
      <SecondaryRail items={railItems} aria-label="Sections" />
      {railItems.map((item) => (
        <TabsContent key={item.id} value={item.id}>
          {item.label} panel
        </TabsContent>
      ))}
    </Tabs>,
  );
}

describe('SecondaryRail', () => {
  it('renders one tab per item with its label as the accessible name', () => {
    renderRail();
    const list = screen.getByRole('tablist', { name: 'Sections' });
    expect(list).toBeInTheDocument();
    for (const item of items) {
      expect(screen.getByRole('tab', { name: item.label })).toBeInTheDocument();
    }
  });

  it('marks the default item active and shows only its panel', () => {
    renderRail('health');
    expect(screen.getByRole('tab', { name: 'Health' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tab', { name: 'Overview' })).toHaveAttribute('aria-selected', 'false');
    expect(screen.getByText('Health panel')).toBeInTheDocument();
    expect(screen.queryByText('Overview panel')).not.toBeInTheDocument();
  });

  it('switches the active section and panel on selection', async () => {
    const user = userEvent.setup();
    renderRail('overview');
    await user.click(screen.getByRole('tab', { name: 'Output' }));
    expect(screen.getByRole('tab', { name: 'Output' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText('Output panel')).toBeInTheDocument();
  });

  it('only renders the items it is given (gating happens in the items array)', () => {
    renderRail('overview', [items[0], items[2]]);
    expect(screen.getByRole('tab', { name: 'Overview' })).toBeInTheDocument();
    expect(screen.queryByRole('tab', { name: 'Health' })).not.toBeInTheDocument();
  });

  it('keeps label text in the DOM but collapses it below lg', () => {
    renderRail();
    const label = screen.getByText('Overview');
    expect(label).toHaveClass('hidden', 'lg:inline');
  });

  it('applies the per-item accent token, defaulting to cyan', () => {
    renderRail();
    expect(screen.getByRole('tab', { name: 'Health' })).toHaveStyle({
      '--rail-accent': 'var(--arc-accent-green)',
    });
    expect(screen.getByRole('tab', { name: 'Overview' })).toHaveStyle({
      '--rail-accent': 'var(--arc-accent-cyan)',
    });
  });
});
