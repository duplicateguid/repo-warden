import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NotificationSettings } from './NotificationSettings';
import { defaultNotificationPreferences } from '../../lib/notification-types';

const api = vi.hoisted(() => ({
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
}));
const sync = vi.hoisted(() => vi.fn());

vi.mock('../../api/notifications', () => ({
  getNotificationPreferences: api.getNotificationPreferences,
  updateNotificationPreferences: api.updateNotificationPreferences,
}));

vi.mock('../../context/NotificationContext', () => ({
  useNotificationContext: () => ({ updatePreferences: sync }),
}));

vi.mock('sonner', () => ({ toast: { error: vi.fn() } }));

beforeEach(() => {
  vi.clearAllMocks();
  api.getNotificationPreferences.mockResolvedValue(defaultNotificationPreferences());
  api.updateNotificationPreferences.mockImplementation((p) => Promise.resolve(p));
  Object.defineProperty(globalThis, 'Notification', {
    configurable: true,
    value: { permission: 'granted', requestPermission: vi.fn().mockResolvedValue('granted') },
  });
});

afterEach(() => {
  cleanup();
});

async function renderLoaded() {
  render(<NotificationSettings />);
  expect(await screen.findByText('Enable notifications')).toBeInTheDocument();
}

/** The single switch belonging to a titled toggle card, found by its label text. */
function switchNear(label: RegExp): HTMLElement {
  let container = screen.getByText(label).parentElement;
  while (container) {
    const switches = within(container).queryAllByRole('switch');
    if (switches.length === 1) return switches[0];
    container = container.parentElement;
  }
  throw new Error(`no single switch near ${label}`);
}

describe('NotificationSettings', () => {
  it('renders a row for every category', async () => {
    await renderLoaded();
    // Scoped to the matrix: category labels also appear on the test-delivery
    // buttons, so an unscoped text query would pass on the wrong element.
    for (const [cat, label] of Object.entries({
      refresh: 'Git',
      security: 'Security',
      command: 'Commands',
      system: 'System',
    })) {
      const row = screen.getByTestId(`category-row-${cat}`);
      expect(within(row).getByText(label)).toBeInTheDocument();
    }
  });

  it('disabling a category persists categories.<cat>.enabled = false (B1)', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    await user.click(screen.getByRole('switch', { name: 'Security notifications' }));

    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({
          categories: expect.objectContaining({ security: expect.objectContaining({ enabled: false }) }),
          mutedTypes: [],
        }),
      );
    });
    // The live hook is kept in step optimistically.
    expect(sync).toHaveBeenCalled();
  });

  // B3 was "success is rankable but unpickable, so it is silently dropped".
  // It is now reachable as its own switch rather than as a floor, because
  // success is a valence and the floor is a magnitude.
  it('exposes success as an independent per-category switch (B3)', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    const successSwitches = screen.getAllByRole('switch', { name: /success notifications$/ });
    expect(successSwitches.length).toBeGreaterThan(0);
    await user.click(successSwitches[0]);

    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({
          categories: expect.objectContaining({
            refresh: expect.objectContaining({ includeSuccess: false }),
          }),
        }),
      );
    });
  });

  // The other half of B3: success must not creep back onto the floor picker,
  // where its presence would once again assert that success outranks info.
  it('does not offer success as a severity floor', async () => {
    await renderLoaded();

    expect(screen.queryByRole('button', { name: 'success' })).not.toBeInTheDocument();
    for (const floor of ['info', 'warning', 'error']) {
      expect(screen.getAllByRole('button', { name: floor }).length).toBeGreaterThan(0);
    }
  });

  it('changes the digest window through the segmented control', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    await user.click(screen.getByRole('button', { name: '5m' }));

    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ digest: expect.objectContaining({ window: '5m' }) }),
      );
    });
  });

  it('turning the master switch off persists enabled = false', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    // The master switch is the first switch rendered, above the category matrix.
    await user.click(screen.getAllByRole('switch')[0]);

    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ enabled: false }),
      );
    });
  });

  it('persists digest sub-toggles and delivery fallbacks', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    await user.click(switchNear(/desktop only when tab is hidden/i));
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ desktopWhenHidden: false }),
      );
    });

    await user.click(switchNear(/collapse repeats/i));
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ collapseRepeats: false }),
      );
    });

    await user.click(switchNear(/always break out errors/i));
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ digest: expect.objectContaining({ breakOutErrors: false }) }),
      );
    });

    await user.click(switchNear(/digest desktop notifications too/i));
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({ digest: expect.objectContaining({ includeDesktop: false }) }),
      );
    });
  });

  it('enabling a category desktop toggle with permission persists desktop = true', async () => {
    const user = userEvent.setup();
    await renderLoaded();

    // Permission is already granted in beforeEach, so no prompt — persists directly.
    await user.click(screen.getByRole('switch', { name: 'Git desktop notifications' }));
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({
          categories: expect.objectContaining({ refresh: expect.objectContaining({ desktop: true }) }),
        }),
      );
    });
  });

  it('grants permission then persists desktop when the browser allows it', async () => {
    const requestPermission = vi.fn().mockResolvedValue('granted');
    Object.defineProperty(globalThis, 'Notification', {
      configurable: true,
      value: { permission: 'default', requestPermission },
    });
    const user = userEvent.setup();
    await renderLoaded();

    await user.click(screen.getByRole('switch', { name: 'System desktop notifications' }));
    await waitFor(() => expect(requestPermission).toHaveBeenCalled());
    await waitFor(() => {
      expect(api.updateNotificationPreferences).toHaveBeenCalledWith(
        expect.objectContaining({
          categories: expect.objectContaining({ system: expect.objectContaining({ desktop: true }) }),
        }),
      );
    });
  });
});

