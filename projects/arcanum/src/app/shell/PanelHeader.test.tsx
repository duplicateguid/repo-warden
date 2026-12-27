import { describe, expect, it } from 'vitest';
import { render, screen, type RenderResult } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { PanelHeader } from './PanelHeader';
import { ShellProvider, TopbarActions, useTopbar, type TopbarMeta } from './ShellContext';
import { NotificationProvider } from '../context/NotificationContext';

function MetaPublisher({ meta }: { meta: TopbarMeta }) {
  useTopbar(meta);
  return null;
}

function renderHeader(
  meta: TopbarMeta,
  props?: Partial<Parameters<typeof PanelHeader>[0]>,
): RenderResult {
  return render(
    <MemoryRouter>
      <NotificationProvider>
        <ShellProvider>
          <MetaPublisher meta={meta} />
          <PanelHeader title="Repositories" {...props} />
        </ShellProvider>
      </NotificationProvider>
    </MemoryRouter>,
  );
}

describe('PanelHeader', () => {
  it('renders the active title and published subtitle', () => {
    renderHeader({ subtitle: '24 tracked', showSearch: false });
    expect(screen.getByRole('heading', { name: 'Repositories' })).toBeInTheDocument();
    expect(screen.getByText('24 tracked')).toBeInTheDocument();
  });

  it('hosts the active view\'s actions beside the title', () => {
    render(
      <MemoryRouter>
        <NotificationProvider>
          <ShellProvider>
            <PanelHeader title="Repositories" />
            <TopbarActions><button type="button">Sync All</button></TopbarActions>
          </ShellProvider>
        </NotificationProvider>
      </MemoryRouter>,
    );
    expect(screen.getByTestId('topbar-actions')).toContainElement(screen.getByRole('button', { name: 'Sync All' }));
  });

  it.each([
    { summons: undefined, shown: false },
    { summons: 0, shown: false },
    { summons: 3, shown: true },
  ])('shows the Summons count before the bell only while sessions wait ($summons)', ({ summons, shown }) => {
    renderHeader({ showSearch: false }, { summons });
    const link = screen.queryByRole('link', { name: /^Summons: 3 agent sessions/ });
    expect(link !== null).toBe(shown);
    if (!link) return;
    expect(link).toHaveAttribute('href', '/familiars?state=needs-you&group=state');
    const bell = screen.getByRole('button', { name: /notifications/i });
    expect(link.compareDocumentPosition(bell) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('prefers a published title override over the destination label', () => {
    renderHeader({ title: 'Settings', showSearch: false });
    expect(screen.getByRole('heading', { name: 'Settings' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Repositories' })).not.toBeInTheDocument();
  });

  it('hides the search box unless the destination opts in', () => {
    renderHeader({ showSearch: false });
    expect(screen.queryByRole('textbox', { name: 'Search' })).not.toBeInTheDocument();
  });

  it('shows a search box with the published placeholder when enabled', () => {
    renderHeader({ showSearch: true, searchPlaceholder: 'Search repositories…' });
    const input = screen.getByRole('textbox', { name: 'Search' });
    expect(input).toHaveAttribute('placeholder', 'Search repositories…');
  });

  it('lets the user type into the shared search box', async () => {
    renderHeader({ showSearch: true });
    const input = screen.getByRole('textbox', { name: 'Search' });
    await userEvent.type(input, 'arc');
    expect(input).toHaveValue('arc');
  });

  it('clears the search query on Escape and keeps focus in the field', async () => {
    renderHeader({ showSearch: true });
    const input = screen.getByRole('textbox', { name: 'Search' });
    await userEvent.type(input, 'arc{Escape}');
    expect(input).toHaveValue('');
    expect(input).toHaveFocus();
  });

  it('leaves Escape alone when the search box is already empty', async () => {
    renderHeader({ showSearch: true });
    const input = screen.getByRole('textbox', { name: 'Search' });
    input.focus();
    const notCancelled = input.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
    );
    expect(notCancelled).toBe(true);
  });

  it('renders the notification bell', () => {
    renderHeader({ showSearch: false });
    expect(screen.getByRole('button', { name: 'Notifications' })).toBeInTheDocument();
  });

  it('pins the Arcanum sigil to the root route', () => {
    renderHeader({ showSearch: false });
    const logo = screen.getByRole('link', { name: 'Arcanum' });
    expect(logo).toHaveAttribute('href', '/');
    expect(logo).toHaveAttribute('title', 'Arcanum');
  });

  it('shows the build version in the Arcanum sigil tooltip when known', () => {
    renderHeader({ showSearch: false }, { buildVersion: '0.40.1' });
    expect(screen.getByRole('link', { name: 'Arcanum v0.40.1' })).toHaveAttribute('title', 'Arcanum v0.40.1');
  });

  it('renders the navigation and status it is handed, navigation before the search', () => {
    renderHeader(
      { showSearch: true },
      { navigation: <nav aria-label="Primary" />, status: <span>Docs running</span> },
    );
    const nav = screen.getByRole('navigation', { name: 'Primary' });
    const search = screen.getByRole('textbox', { name: 'Search' });
    expect(nav.compareDocumentPosition(search) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByText('Docs running')).toBeInTheDocument();
  });
});
