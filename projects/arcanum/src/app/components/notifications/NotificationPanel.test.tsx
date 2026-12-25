import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, useLocation } from 'react-router';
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
    timestamp: new Date().toISOString(),
    read: false,
    ...overrides,
  };
}

function setContext(notifications: NotificationData[]) {
  const deleteNotifications = vi.fn().mockResolvedValue(undefined);
  const setPanelOpen = vi.fn();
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
    setPanelOpen,
    preferences: { enabled: true, browserNotify: false, mutedTypes: [], minSeverity: 'info' },
    updatePreferences: vi.fn(),
  } as unknown as UseNotificationsReturn);
  return { deleteNotifications, setPanelOpen };
}

describe('NotificationPanel', () => {
  beforeEach(() => {
    mockedCtx.mockReset();
  });

  it('navigates when a repo-scoped notification is activated', async () => {
    setContext([makeNotification()]);
    const onNavigate = vi.fn();
    renderPanel(onNavigate);

    const row = screen.getByText('Vulnerability found').closest('button') as HTMLElement;
    expect(row).not.toBeNull();
    await userEvent.click(row);
    expect(onNavigate).toHaveBeenCalledWith('arcanum', 'security');
  });

  it('does not make a row interactive when it has no repoId', () => {
    setContext([makeNotification({ id: 'n2', repoId: undefined, type: 'system.info' })]);
    renderPanel();
    expect(screen.getByText('Vulnerability found').closest('button')).toBeNull();
  });

  it('clears every notification', async () => {
    const { deleteNotifications } = setContext([makeNotification()]);
    renderPanel();
    await userEvent.click(screen.getByRole('button', { name: /clear/i }));
    expect(deleteNotifications).toHaveBeenCalledWith(['n1']);
  });
  it('follows an explicit action URL instead of the repo-detail fallback', async () => {
    setContext([makeNotification({
      type: 'system.notice',
      repoId: 'arcanum',
      actionUrl: '/settings?section=notifications',
    })]);
    const onNavigate = vi.fn();
    renderPanel(onNavigate);

    await userEvent.click(screen.getByText('Vulnerability found').closest('button') as HTMLElement);

    expect(screen.getByTestId('location')).toHaveTextContent(
      '/settings?section=notifications',
    );
    expect(onNavigate).not.toHaveBeenCalled();
  });

  it('ignores a non-relative action URL and keeps the repo-detail fallback', async () => {
    setContext([makeNotification({ actionUrl: 'https://example.invalid/elsewhere' })]);
    const onNavigate = vi.fn();
    renderPanel(onNavigate);

    await userEvent.click(screen.getByText('Vulnerability found').closest('button') as HTMLElement);

    expect(onNavigate).toHaveBeenCalledWith('arcanum', 'security');
    expect(screen.getByTestId('location')).toHaveTextContent('/');
  });

  it('makes a row with an action URL but no repo clickable', async () => {
    setContext([makeNotification({
      type: 'system.notice',
      repoId: undefined,
      actionUrl: '/settings',
    })]);
    renderPanel();

    await userEvent.click(screen.getByText('Vulnerability found').closest('button') as HTMLElement);

    expect(screen.getByTestId('location')).toHaveTextContent('/settings');
  });

  // The shell and the bell stay mounted across route changes, so a panel that
  // routes without closing itself is left hanging (with its backdrop) over the
  // destination. The repo-detail path closes via the bell's onNavigate wrapper;
  // the deep-link path has to close itself.
  it.each([
    ['deep link', { actionUrl: '/settings?section=notifications' }, true],
    ['repo-detail fallback', {}, false],
  ] as const)('closes the panel itself only on the %s path', async (_label, overrides, closesItself) => {
    const { setPanelOpen } = setContext([makeNotification(overrides)]);
    renderPanel();

    await userEvent.click(screen.getByText('Vulnerability found').closest('button') as HTMLElement);

    if (closesItself) {
      expect(setPanelOpen).toHaveBeenCalledWith(false);
    } else {
      expect(setPanelOpen).not.toHaveBeenCalled();
    }
  });
});

function LocationProbe() {
  const location = useLocation();
  return <span data-testid="location">{`${location.pathname}${location.search}`}</span>;
}

function renderPanel(onNavigate = vi.fn()) {
  return render(
    <MemoryRouter initialEntries={['/']}>
      <NotificationPanel onNavigate={onNavigate} />
      <LocationProbe />
    </MemoryRouter>,
  );
}
