import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import type { DestinationContext } from '../../shell/destinations';
import { Dock } from './Dock';

const NONE: DestinationContext = { installedPlugins: [] };
const WITH_CLUSTERS: DestinationContext = {
  installedPlugins: [{ name: 'clusters', type: 'aspect', shortDescription: 'Kubernetes clusters' }],
};

function renderDock(ctx = NONE, initialPath = '/') {
  return render(
    <MemoryRouter initialEntries={[initialPath]}>
      <Dock destinationContext={ctx} />
    </MemoryRouter>,
  );
}

const linkNames = () => screen.getAllByRole('link').map((link) => link.getAttribute('aria-label'));
const cardOf = (name: string) => screen.getByRole('link', { name }).querySelector<HTMLElement>('[data-dock-card]')!;

describe('Tarot Dock', () => {
  it.each([
    ['without clusters', NONE, ['Repositories', 'Pull Requests', 'Codex', 'Stats', 'Settings']],
    ['with clusters', WITH_CLUSTERS, ['Repositories', 'Pull Requests', 'Clusters', 'Codex', 'Stats', 'Settings']],
  ])('lists the destinations %s, Settings last', (_what, ctx, names) => {
    renderDock(ctx);
    expect(screen.getByRole('navigation', { name: 'Primary' })).toBeInTheDocument();
    expect(linkNames()).toEqual(names);
  });

  it('names each icon-only card and numbers it in order', () => {
    renderDock();
    const numerals = ['I', 'II', 'III', 'IV', 'V'];
    screen.getAllByRole('link').forEach((link, index) => {
      expect(link).toHaveAttribute('title', link.getAttribute('aria-label'));
      expect(link).toHaveTextContent(numerals[index]);
    });
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute('href', '/settings');
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute('data-destination', 'settings');
  });

  it.each([
    ['/', 'Repositories'],
    ['/codex', 'Codex'],
    ['/settings', 'Settings'],
  ])('raises the gilt card of the active destination on %s', (path, active) => {
    renderDock(NONE, path);
    expect(screen.getByRole('link', { name: active })).toHaveAttribute('aria-current', 'page');
    expect(cardOf(active)).toHaveAttribute('data-pinned');
    expect(cardOf(active).style.transform).toBe('translateY(-4px)');
    expect(document.querySelectorAll('[data-pinned]')).toHaveLength(1);
  });

  it('fans the other cards about the middle one', () => {
    renderDock(NONE, '/settings');
    expect(cardOf('Repositories').style.transform).toBe('translateY(2px) rotate(-6deg)');
    expect(cardOf('Codex').style.transform).toBe('translateY(0px) rotate(0deg)');
  });

  it('moves the raised card with keyboard navigation', async () => {
    const user = userEvent.setup();
    renderDock();
    await user.tab();
    await user.tab();
    expect(screen.getByRole('link', { name: 'Pull Requests' })).toHaveFocus();
    await user.keyboard('{Enter}');
    expect(cardOf('Pull Requests')).toHaveAttribute('data-pinned');
    expect(cardOf('Repositories')).not.toHaveAttribute('data-pinned');
  });

  it('keeps each target at the dock item size, on paper in an explicit ink', () => {
    renderDock();
    expect(screen.getByRole('link', { name: 'Stats' })).toHaveClass('w-[var(--arc-dock-item)]', 'h-[var(--arc-dock-item)]');
    expect(cardOf('Stats')).toHaveClass('arc-paper', 'arc-paper-card', 'text-[var(--arc-text-primary)]');
  });
});
