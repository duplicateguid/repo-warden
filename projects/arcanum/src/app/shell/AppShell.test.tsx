import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { NotificationProvider } from '../context/NotificationContext';
import { ShellProvider } from './ShellContext';
import { Surface } from '../skins/primitives/Surface';
import { AppShell } from './AppShell';

function renderShell(initialPath: string) {
  return render(
    <NotificationProvider>
      <ShellProvider>
        <MemoryRouter initialEntries={[initialPath]}>
          <AppShell destinationContext={{ installedPlugins: [{ name: 'clusters', type: 'aspect', shortDescription: 'Kubernetes clusters' }] }}>
            <div>content</div>
          </AppShell>
        </MemoryRouter>
      </ShellProvider>
    </NotificationProvider>,
  );
}

describe('AppShell', () => {
  it.each([
    { path: '/', title: 'Repositories' },
    { path: '/clusters', title: 'Clusters' },
    { path: '/pull-requests', title: 'Pull Requests' },
  ])('shows the $title title for $path', ({ path, title }) => {
    renderShell(path);
    expect(screen.getByRole('heading', { name: title })).toBeInTheDocument();
  });

  it('renders the routed content and the primary dock', () => {
    renderShell('/');
    expect(screen.getByText('content')).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Primary' })).toBeInTheDocument();
  });

  it('draws the panels of the routed content open on a paper skin', () => {
    localStorage.clear();
    render(
      <NotificationProvider>
        <ShellProvider>
          <MemoryRouter initialEntries={['/']}>
            <AppShell destinationContext={{ installedPlugins: [] }}>
              <Surface data-testid="panel">content</Surface>
            </AppShell>
          </MemoryRouter>
        </ShellProvider>
      </NotificationProvider>,
    );
    expect(screen.getByTestId('panel')).toHaveClass('arc-block');
  });

  it('places the primary navigation inside the panel header', () => {
    renderShell('/');
    expect(screen.getByRole('banner')).toContainElement(screen.getByRole('navigation', { name: 'Primary' }));
    expect(screen.getByRole('banner')).toContainElement(screen.getByRole('link', { name: /^Arcanum/ }));
  });

  it('shows the Summons count in the header while sessions wait', () => {
    render(
      <NotificationProvider>
        <ShellProvider>
          <MemoryRouter initialEntries={['/']}>
            <AppShell destinationContext={{ installedPlugins: [] }} summons={2}>
              <div>content</div>
            </AppShell>
          </MemoryRouter>
        </ShellProvider>
      </NotificationProvider>,
    );
    expect(screen.getByRole('banner')).toContainElement(screen.getByRole('link', { name: 'Summons: 2 agent sessions waiting for you' }));
  });

  it('shows no Summons count when it is given none', () => {
    renderShell('/');
    expect(screen.queryByRole('link', { name: /^Summons/ })).not.toBeInTheDocument();
  });

  it('wraps content in a centered, capped floating panel', () => {
    const { container } = renderShell('/');
    const wrapper = container.querySelector('[data-shell-content]');
    expect(wrapper).not.toBeNull();
    expect(wrapper).toHaveClass('max-w-[var(--arc-workspace-max)]', 'arc-glass-content');
    expect(wrapper).toContainElement(screen.getByText('content'));
  });
});
