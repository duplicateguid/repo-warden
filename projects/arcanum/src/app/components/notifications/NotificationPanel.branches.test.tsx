import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { NotificationPanel } from './NotificationPanel';
import type { NotificationData } from '../../lib/notification-types';
import type { UseNotificationsReturn } from '../../hooks/useNotifications';

vi.mock('../../context/NotificationContext', () => ({
  useNotificationContext: vi.fn(),
}));

import { useNotificationContext } from '../../context/NotificationContext';

const mockedCtx = vi.mocked(useNotificationContext);

function makeNotification(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'security.alert',
    severity: 'warning',
    title: 'Vulnerability found',
    detail: 'A dependency needs patching',
    repoId: 'arcanum',
    timestamp: '2026-06-30T20:50:00.000Z',
    read: false,
    ...overrides,
  };
}

function setContext(partial: Partial<UseNotificationsReturn> = {}) {
  const notifications = partial.notifications ?? [];
  const deleteNotifications = vi.fn().mockResolvedValue(undefined);
  mockedCtx.mockReturnValue({
    notifications,
    unreadCount: notifications.filter(n => !n.read).length,
    isConnected: true,
    isLoading: false,
    markRead: vi.fn(),
    markAllRead: vi.fn(),
    deleteNotifications,
    refresh: vi.fn(),
    panelOpen: true,
    setPanelOpen: vi.fn(),
    preferences: { enabled: true, browserNotify: false, mutedTypes: [], minSeverity: 'info' },
    updatePreferences: vi.fn(),
    ...partial,
  } as unknown as UseNotificationsReturn);
  return { deleteNotifications };
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('NotificationPanel branch coverage', () => {
  it('shows the loading spinner while notifications are loading', () => {
    const { container } = renderPanel({ isLoading: true });

    expect(container.querySelector('.animate-spin')).toBeInTheDocument();
    expect(screen.queryByText('No notifications')).not.toBeInTheDocument();
  });

  it('shows the empty state when there are no notifications', () => {
    renderPanel();

    expect(screen.getByText('No notifications')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /clear/i })).not.toBeInTheDocument();
  });

  it('lists every category unfiltered and clears all of them at once', async () => {
    const securityNotification = makeNotification({ id: 'security-1', type: 'security.scan.complete' });
    const gitNotification = makeNotification({ id: 'git-1', type: 'refresh.done', title: 'Refresh complete' });
    const systemNotification = makeNotification({ id: 'system-1', type: 'system.info', title: 'System notice' });
    const { deleteNotifications } = renderPanel({
      notifications: [securityNotification, gitNotification, systemNotification],
    });

    // No category tab bar: every notification is visible at once.
    expect(screen.getByText('Vulnerability found')).toBeInTheDocument();
    expect(screen.getByText('Refresh complete')).toBeInTheDocument();
    expect(screen.getByText('System notice')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^security$/i })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: /clear all/i }));

    expect(deleteNotifications).toHaveBeenCalledWith(['security-1', 'git-1', 'system-1']);
  });

  it('collapses adjacent repeats and formats timestamps', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-06-30T21:00:00.000Z'));

    renderPanel({
      notifications: [
        makeNotification({ id: 'newer', title: 'Latest vulnerability', timestamp: '2026-06-30T20:50:00.000Z' }),
        makeNotification({ id: 'older', title: 'Older vulnerability', timestamp: '2026-06-30T20:40:00.000Z' }),
      ],
    });

    expect(screen.getByText('Latest vulnerability')).toBeInTheDocument();
    expect(screen.queryByText('Older vulnerability')).not.toBeInTheDocument();
    expect(screen.getByText('10m ago')).toBeInTheDocument();
  });

  it('activates repo notifications from the keyboard using an explicit metadata tab', () => {
    const onNavigate = vi.fn();
    renderPanel({
      notifications: [makeNotification({ metadata: { tab: 'pull-requests' }, type: 'command.done' })],
    }, onNavigate);

    const row = screen.getByText('Vulnerability found').closest('button') as HTMLElement;
    fireEvent.click(row);

    expect(onNavigate).toHaveBeenCalledWith('arcanum', 'pull-requests');
  });
});

function renderPanel(partial: Partial<UseNotificationsReturn> = {}, onNavigate = vi.fn()) {
  const context = setContext(partial);
  const view = render(
    <MemoryRouter initialEntries={['/']}>
      <NotificationPanel onNavigate={onNavigate} />
    </MemoryRouter>,
  );
  return { ...context, ...view };
}
