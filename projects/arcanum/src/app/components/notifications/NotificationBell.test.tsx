import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { NotificationBell, countNeedingAttention, formatBadge, notificationLabel } from './NotificationBell';
import type { UseNotificationsReturn } from '../../hooks/useNotifications';
import type { NotificationData } from '../../lib/notification-types';

vi.mock('../../context/NotificationContext', () => ({
  useNotificationContext: vi.fn(),
}));

vi.mock('./NotificationPanel', () => ({
  NotificationPanel: () => <div data-testid="panel" />,
}));

import { useNotificationContext } from '../../context/NotificationContext';

const mockedCtx = vi.mocked(useNotificationContext);

function setContext(partial: Partial<UseNotificationsReturn>) {
  mockedCtx.mockReturnValue({
    notifications: [],
    unreadCount: 0,
    isConnected: true,
    isLoading: false,
    markRead: vi.fn(),
    markAllRead: vi.fn(),
    deleteNotifications: vi.fn(),
    refresh: vi.fn(),
    panelOpen: false,
    setPanelOpen: vi.fn(),
    preferences: { enabled: true, browserNotify: false, mutedTypes: [], minSeverity: 'info' },
    updatePreferences: vi.fn(),
    ...partial,
  } as unknown as UseNotificationsReturn);
}

describe('NotificationBell', () => {
  beforeEach(() => {
    mockedCtx.mockReset();
  });

  it('shows an unread badge and toggles the panel open', async () => {
    const setPanelOpen = vi.fn();
    setContext({ unreadCount: 3, panelOpen: false, setPanelOpen });
    render(<NotificationBell />);

    expect(screen.getByText('3')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button'));
    expect(setPanelOpen).toHaveBeenCalledWith(true);
  });

  it('caps the unread badge at 99+', () => {
    setContext({ unreadCount: 150, panelOpen: false });
    render(<NotificationBell />);
    expect(screen.getByText('99+')).toBeInTheDocument();
  });

  it('renders a backdrop that closes the panel when open', async () => {
    const setPanelOpen = vi.fn();
    setContext({ unreadCount: 0, panelOpen: true, setPanelOpen });
    render(<NotificationBell />);

    expect(screen.getByTestId('panel')).toBeInTheDocument();
    const backdrop = screen.getByRole('button', { name: /close notifications/i });
    expect(backdrop).toHaveAttribute('tabindex', '-1');
    await userEvent.click(backdrop);
    expect(setPanelOpen).toHaveBeenCalledWith(false);
  });

  it('names what the badge counts instead of leaving a bare number', () => {
    setContext({ unreadCount: 50, notifications: [notification({ severity: 'info' })] });
    render(<NotificationBell />);
    const bell = screen.getByRole('button', { name: /Notifications/ });
    expect(bell).toHaveAccessibleName('Notifications, 50 unread notifications');
    expect(bell).toHaveAttribute('title', 'Notifications, 50 unread notifications');
    expect(screen.getByTestId('notification-badge')).toHaveAttribute('aria-hidden', 'true');
  });

  it('calls out the actionable subset when something needs attention', () => {
    setContext({
      unreadCount: 50,
      notifications: [
        notification({ id: 'a', severity: 'error' }),
        notification({ id: 'b', severity: 'warning' }),
        notification({ id: 'c', severity: 'info' }),
      ],
    });
    render(<NotificationBell />);
    expect(screen.getByRole('button', { name: /Notifications/ })).toHaveAccessibleName(
      'Notifications, 50 unread notifications, 2 needing attention',
    );
    expect(screen.getByTestId('notification-badge')).toHaveAttribute('data-attention', 'true');
  });

  it('keeps a purely informational pile quiet', () => {
    setContext({ unreadCount: 50, notifications: [notification({ severity: 'success' })] });
    render(<NotificationBell />);
    expect(screen.getByTestId('notification-badge')).toHaveAttribute('data-attention', 'false');
  });

  it('omits the badge entirely when nothing is unread', () => {
    setContext({ unreadCount: 0 });
    render(<NotificationBell />);
    expect(screen.queryByTestId('notification-badge')).not.toBeInTheDocument();
    expect(screen.getByRole('button')).toHaveAccessibleName('Notifications');
  });
});

function notification(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'refresh',
    severity: 'info',
    title: 'Something happened',
    timestamp: '2024-01-01T00:00:00Z',
    read: false,
    ...overrides,
  };
}

describe('countNeedingAttention', () => {
  it.each([
    ['no notifications', [], 0],
    ['unread info only', [{ severity: 'info' as const, read: false }], 0],
    ['unread error', [{ severity: 'error' as const, read: false }], 1],
    ['unread warning', [{ severity: 'warning' as const, read: false }], 1],
    ['read error', [{ severity: 'error' as const, read: true }], 0],
    [
      'a mixed pile',
      [
        { severity: 'error' as const, read: false },
        { severity: 'warning' as const, read: false },
        { severity: 'error' as const, read: true },
        { severity: 'success' as const, read: false },
      ],
      2,
    ],
  ])('counts %s as %#', (_name, items, expected) => {
    const list = items.map((item, i) => notification({ id: `n${i}`, ...item }));
    expect(countNeedingAttention(list)).toBe(expected);
  });

  it.each([
    { name: 'a warning needs attention', severity: 'warning' as const, want: 1 },
    { name: 'an informational notification does not', severity: 'info' as const, want: 0 },
  ])('$name', ({ severity, want }) => {
    const item = notification({ type: 'security.scan.complete', severity, read: false });
    expect(countNeedingAttention([item])).toBe(want);
  });
});

describe('formatBadge', () => {
  it.each([
    [0, '0'],
    [1, '1'],
    [50, '50'],
    [99, '99'],
    [100, '99+'],
    [4000, '99+'],
  ])('renders %i as %s', (count, expected) => {
    expect(formatBadge(count)).toBe(expected);
  });
});

describe('notificationLabel', () => {
  it.each([
    [0, 0, 'Notifications'],
    [1, 0, 'Notifications, 1 unread notification'],
    [50, 0, 'Notifications, 50 unread notifications'],
    [50, 3, 'Notifications, 50 unread notifications, 3 needing attention'],
    [1, 1, 'Notifications, 1 unread notification, 1 needing attention'],
  ])('names %i unread / %i needing attention', (unread, attention, expected) => {
    expect(notificationLabel(unread, attention)).toBe(expected);
  });
});
