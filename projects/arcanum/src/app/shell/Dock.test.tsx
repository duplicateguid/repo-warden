import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { Dock } from './Dock';
import type { DestinationContext } from './destinations';

function renderDock(ctx: DestinationContext, initialPath = '/') {
  return render(
    <MemoryRouter initialEntries={[initialPath]}>
      <Dock destinationContext={ctx} />
    </MemoryRouter>,
  );
}

const clustersAspect = { name: 'clusters', type: 'aspect', shortDescription: 'Kubernetes clusters' } as const;

describe('Dock', () => {
  it('exposes the primary navigation landmark', () => {
    renderDock({ installedPlugins: [] });
    expect(screen.getByRole('navigation', { name: 'Primary' })).toBeInTheDocument();
  });

  it('renders one icon link per enabled destination', () => {
    renderDock({ installedPlugins: [clustersAspect] });
    for (const name of ['Repositories', 'Pull Requests', 'Clusters', 'Codex']) {
      expect(screen.getByRole('link', { name })).toBeInTheDocument();
    }
  });

  it('hides Clusters until its optional aspect is enabled', () => {
    renderDock({ installedPlugins: [] });
    expect(screen.getByRole('link', { name: 'Codex' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Clusters' })).not.toBeInTheDocument();
  });

  it('uses each destination label as the icon-only link accessible name', () => {
    renderDock({ installedPlugins: [] });
    const repositories = screen.getByRole('link', { name: 'Repositories' });
    expect(repositories).toHaveAttribute('aria-label', 'Repositories');
    expect(repositories).toHaveAttribute('title', 'Repositories');
  });

  it('marks the active destination via aria-current', () => {
    renderDock({ installedPlugins: [clustersAspect] }, '/clusters');
    expect(screen.getByRole('link', { name: 'Clusters' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('link', { name: 'Repositories' })).not.toHaveAttribute('aria-current');
  });

  it('renders Settings as a link to /settings', () => {
    renderDock({ installedPlugins: [] });
    const settings = screen.getByRole('link', { name: 'Settings' });
    expect(settings).toHaveAttribute('href', '/settings');
    expect(settings).toHaveAttribute('data-destination', 'settings');
  });

  it('marks Settings active when on the settings route', () => {
    renderDock({ installedPlugins: [] }, '/settings');
    expect(screen.getByRole('link', { name: 'Settings' })).toHaveAttribute('aria-current', 'page');
  });
});
