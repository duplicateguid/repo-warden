import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { LayoutDashboard } from 'lucide-react';
import { Tabs } from '@loom/ui/tabs';
import { renderUnderSkin } from '../skins/primitives/skinFixture';
import type { SkinId } from '../skins/registry';
import { ShellDock, ShellRail } from './skinnedNav';

vi.mock('../api/client', () => ({
  api: {
    getConfig: vi.fn().mockResolvedValue({}),
    updateConfig: vi.fn().mockResolvedValue(undefined),
  },
}));

const context = { installedPlugins: [] };
const items = [{ id: 'overview', label: 'Overview', icon: LayoutDashboard }];

const dock = (
  <MemoryRouter>
    <ShellDock destinationContext={context} />
  </MemoryRouter>
);
const rail = (
  <Tabs defaultValue="overview">
    <ShellRail items={items} aria-label="Sections" />
  </Tabs>
);

describe('skinned navigation', () => {
  afterEach(() => localStorage.clear());

  // Runs first: nothing has loaded the presenters yet.
  it('holds the place of each presenter while it loads', async () => {
    const view = render(<>{dock}{rail}</>);
    const nav = screen.getByRole('navigation', { name: 'Primary' });
    expect(nav).toHaveAttribute('aria-busy', 'true');
    // Four destinations, the divider and Settings, as the loaded dock has.
    expect(nav.children).toHaveLength(6);
    expect(view.container.querySelector('[data-rail-placeholder]')).toHaveClass('w-14', 'lg:w-52');
    expect(await screen.findByRole('link', { name: 'Settings' })).toBeInTheDocument();
    expect(await screen.findByRole('tab', { name: 'Overview' })).toBeInTheDocument();
  });

  it.each<[SkinId, number]>([
    ['ledger', 0],
    ['tarot', 1],
  ])('renders the %s dock and rail', async (skin, paper) => {
    renderUnderSkin(skin, <>{dock}{rail}</>);
    const settings = await screen.findByRole('link', { name: 'Settings' });
    const tab = await screen.findByRole('tab', { name: 'Overview' });
    expect(settings.querySelectorAll('[data-dock-card]')).toHaveLength(paper);
    expect(tab.querySelectorAll('[data-rail-strip]')).toHaveLength(paper);
  });
});
