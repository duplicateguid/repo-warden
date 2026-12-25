import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { TestDeliveryCard } from './TestDeliveryCard';
import * as api from '../../api/notifications';

vi.mock('../../api/notifications', async () => {
  const actual = await vi.importActual<typeof api>('../../api/notifications');
  return { ...actual, sendTestNotification: vi.fn() };
});

const sendTestNotification = vi.mocked(api.sendTestNotification);

describe('TestDeliveryCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('offers a button for every category', () => {
    render(<TestDeliveryCard disabled={false} />);
    for (const label of ['Git', 'Security', 'Commands', 'System']) {
      expect(screen.getByRole('button', { name: new RegExp(label) })).toBeInTheDocument();
    }
  });

  it('disables every button when notifications are off', () => {
    render(<TestDeliveryCard disabled />);
    for (const button of screen.getAllByRole('button')) {
      expect(button).toBeDisabled();
    }
  });

  it('sends for the category that was clicked', async () => {
    sendTestNotification.mockResolvedValue({ delivered: true, desktop: false, digested: false });
    render(<TestDeliveryCard disabled={false} />);

    await userEvent.click(screen.getByRole('button', { name: /Security/ }));

    await waitFor(() => expect(sendTestNotification).toHaveBeenCalledWith('security'));
  });

  // The outcome line is the whole point: a suppressed test that reports nothing
  // is indistinguishable from the invisible-failure bugs this replaced.
  it.each([
    {
      name: 'suppressed',
      result: { delivered: false, desktop: false, digested: false },
      expected: /Suppressed by your current settings/,
    },
    {
      name: 'digested',
      result: { delivered: true, desktop: false, digested: true },
      expected: /held for the next digest/,
    },
    {
      name: 'desktop',
      result: { delivered: true, desktop: true, digested: false },
      expected: /eligible for a desktop popup, subject to browser notification permission and your hidden-tab setting/,
    },
    {
      name: 'panel only',
      result: { delivered: true, desktop: false, digested: false },
      expected: /Delivered to the panel/,
    },
  ])('reports the $name outcome', async ({ result, expected }) => {
    sendTestNotification.mockResolvedValue(result);
    render(<TestDeliveryCard disabled={false} />);

    await userEvent.click(screen.getByRole('button', { name: /Git/ }));

    expect(await screen.findByRole('status')).toHaveTextContent(expected);
  });

  it('reports a failed request rather than appearing to succeed', async () => {
    sendTestNotification.mockRejectedValue(new Error('offline'));
    render(<TestDeliveryCard disabled={false} />);

    await userEvent.click(screen.getByRole('button', { name: /Commands/ }));

    expect(await screen.findByRole('status')).toHaveTextContent(/Could not send the test notification/);
  });
});
