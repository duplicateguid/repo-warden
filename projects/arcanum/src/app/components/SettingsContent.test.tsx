import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { renderSettings, setupMocks, switchNearText } from './settings/settingsFixture';
import { notificationMock } from './settings/settingsMocks';
import { HIDDEN_ATTR } from './settingsSearch';

describe('SettingsContent — extended settings coverage', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('renders the notification matrix, toggles a category, and handles permission and save failures', async () => {
    const user = userEvent.setup();
    const requestPermission = vi.fn().mockResolvedValue('granted');
    Object.defineProperty(globalThis, 'Notification', {
      configurable: true,
      value: { permission: 'default', requestPermission },
    });
    const { unmount } = renderSettings();

    await user.click(await screen.findByText('Notifications'));
    expect(await screen.findByText('Enable notifications')).toBeInTheDocument();

    // Toggling a category off is the flag that replaced the broken mutedTypes
    // category push (B1): it must persist categories.<cat>.enabled = false.
    await user.click(screen.getByRole('switch', { name: 'Security notifications' }));
    await waitFor(() => {
      expect(notificationMock.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({
          categories: expect.objectContaining({
            security: expect.objectContaining({ enabled: false }),
          }),
        }),
      );
    });

    // Enabling a category's desktop column without permission prompts the browser.
    await user.click(screen.getByRole('switch', { name: 'Git desktop notifications' }));
    await waitFor(() => expect(requestPermission).toHaveBeenCalled());

    await user.click(switchNearText('Enable notifications'));
    await waitFor(() => {
      expect(notificationMock.updateNotificationPreferences).toHaveBeenCalledWith(expect.objectContaining({ enabled: false }));
    });

    notificationMock.updateNotificationPreferences.mockRejectedValueOnce(new Error('nope'));
    await user.click(screen.getByRole('switch', { name: 'System notifications' }));
    await waitFor(() => expect(notificationMock.updateNotificationPreferences).toHaveBeenCalled());

    unmount();
  }, 20000);
});

describe('SettingsContent — search', () => {
  beforeEach(() => {
    setupMocks();
  });

  const isShown = (element: HTMLElement) => element.closest(`[${HIDDEN_ATTR}]`) === null;
  const headings = () =>
    screen.queryAllByRole('heading', { level: 2 }).filter(isShown).map((h) => h.textContent);

  it.each([
    { query: 'server port', found: 'Server Port', sections: ['General'] },
    { query: 'SCAN ROOTS', found: 'Scan Roots', sections: ['Repositories'] },
    { query: 'compact density', found: 'Compact density', sections: ['Appearance'] },
    { query: 'constellation flare', found: 'Constellation Flare', sections: ['Appearance'] },
    { query: 'jagged arcs', found: 'Chain Lightning', sections: ['Appearance'] },
    { query: 'show version', found: 'Show version', sections: ['Appearance'] },
    { query: 'card labels', found: 'Card labels', sections: ['Appearance'] },
    { query: 'target branch', found: 'Target Branch', sections: ['Pull Requests'] },
    { query: 'auto-reload', found: 'Auto-reload after update', sections: ['Updates'] },
    { query: 'collapse repeats', found: 'Collapse repeats', sections: ['Notifications'] },
    { query: 'interval', found: 'Cluster Poll Interval', sections: ['General', 'Pull Requests'] },
  ])('finds "$query" under $sections', async ({ query, found, sections }) => {
    renderSettings({ searchQuery: query, clustersEnabled: true });

    await waitFor(() => expect(headings()).toEqual(sections));
    expect(screen.getAllByText(found).some(isShown)).toBe(true);
    // The rows are unhidden in the DOM before React re-renders the empty state.
    await waitFor(() => expect(screen.queryByText(/No settings match/)).not.toBeInTheDocument());
  });

  it('hides the rows that do not match and the rail', async () => {
    const view = renderSettings({ searchQuery: 'server port' });

    await waitFor(() => expect(isShown(screen.getByText('Server Port'))).toBe(true));
    expect(isShown(screen.getByText('Terminal Emulator'))).toBe(false);
    expect(view.container.querySelector('[role="tablist"]')?.parentElement).toHaveClass('hidden');
  });

  it('shows an empty state when nothing matches', async () => {
    renderSettings({ searchQuery: 'zzzz' });

    expect(await screen.findByText(/No settings match/)).toHaveTextContent('zzzz');
    expect(headings()).toEqual([]);
  });

  it('opens collapsed sections without remembering them as open', async () => {
    const user = userEvent.setup();
    const view = renderSettings({ searchQuery: 'glyph' });
    const trigger = await screen.findByRole('button', { name: 'Background Animation' });

    await user.click(trigger);
    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(localStorage.getItem('arcanum-appearance-section-animation')).toBeNull();

    view.search('');
    await user.click(screen.getByRole('tab', { name: 'Appearance' }));
    expect(screen.getByRole('button', { name: 'Background Animation' })).toHaveAttribute('aria-expanded', 'false');
  });

  it('restores the selected section when the query is cleared, keeping unsaved input', async () => {
    const user = userEvent.setup();
    const view = renderSettings();
    await user.click(await screen.findByRole('tab', { name: 'Repositories' }));
    const input = screen.getByLabelText('Scan Roots');
    await user.type(input, '/half/typed');

    view.search('server port');
    await waitFor(() => expect(isShown(screen.getByText('Server Port'))).toBe(true));
    view.search('');

    await waitFor(() => expect(screen.queryByText('Server Port')).not.toBeInTheDocument());
    expect(screen.getByRole('tab', { name: 'Repositories' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByLabelText('Scan Roots')).toBe(input);
    expect(input).toHaveValue('/half/typed');
    expect(view.container.querySelector(`[${HIDDEN_ATTR}]`)).toBeNull();
  });
});
