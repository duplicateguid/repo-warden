import { describe, it, expect, vi } from 'vitest';
import { render, renderHook, screen } from '@testing-library/react';
import { NotificationProvider, useNotificationContext } from './NotificationContext';

const useNotificationsMock = vi.hoisted(() => vi.fn());

vi.mock('../hooks/useNotifications', () => ({
  useNotifications: () => useNotificationsMock(),
}));

describe('NotificationContext', () => {
  it('exposes the notifications hook value to consumers', () => {
    const value = { notifications: [{ id: 'n1' }], unreadCount: 1 };
    useNotificationsMock.mockReturnValue(value);

    function Consumer() {
      const ctx = useNotificationContext();
      return <span data-testid="unread">{ctx.unreadCount}</span>;
    }

    render(
      <NotificationProvider>
        <Consumer />
      </NotificationProvider>,
    );

    expect(screen.getByTestId('unread')).toHaveTextContent('1');
  });

  it('throws when used outside of a provider', () => {
    // Silence the expected React error boundary logging for this negative test.
    const spy = vi.spyOn(console, 'error').mockImplementation(() => {});
    expect(() => renderHook(() => useNotificationContext())).toThrow(
      'useNotificationContext must be used within NotificationProvider',
    );
    spy.mockRestore();
  });
});
