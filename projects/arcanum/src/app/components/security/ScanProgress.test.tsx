import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ScanProgress } from './ScanProgress';
import type { ScanStatus } from './types';

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('ScanProgress', () => {
  it.each([
    ['building', 'Building artifacts...'],
    ['scanning', 'Running security scan...'],
    ['complete', 'Running security scan...'],
    ['failed', 'Running security scan...'],
    ['idle', 'Running security scan...'],
  ] as Array<[ScanStatus, string]>)('renders %s state', (status, statusText) => {
    render(<ScanProgress status={status} />);

    expect(screen.getByText('Build')).toBeInTheDocument();
    expect(screen.getByText('Scan')).toBeInTheDocument();
    expect(screen.getByText(statusText)).toBeInTheDocument();
    expect(screen.getByText('0s')).toBeInTheDocument();
  });

  it('tracks elapsed time and formats minutes', () => {
    vi.useFakeTimers();
    render(<ScanProgress status="scanning" />);

    act(() => {
      vi.advanceTimersByTime(61_000);
    });

    expect(screen.getByText('1m 1s')).toBeInTheDocument();
  });

  it('resets elapsed time when status changes', () => {
    vi.useFakeTimers();
    const { rerender } = render(<ScanProgress status="building" />);

    act(() => {
      vi.advanceTimersByTime(2_000);
    });
    expect(screen.getByText('2s')).toBeInTheDocument();

    rerender(<ScanProgress status="scanning" />);

    expect(screen.getByText('0s')).toBeInTheDocument();
  });

  it('calls onCancel when the cancel button is clicked', async () => {
    const onCancel = vi.fn();
    render(<ScanProgress status="building" onCancel={onCancel} />);

    await userEvent.click(screen.getByTitle('Cancel scan'));

    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it('omits the cancel button when no cancel callback is supplied', () => {
    render(<ScanProgress status="building" />);

    expect(screen.queryByTitle('Cancel scan')).not.toBeInTheDocument();
  });

  it('renders the indeterminate progress bar styling', () => {
    const { container } = render(<ScanProgress status="scanning" />);

    const progress = container.querySelector('[style*="indeterminate"]');
    expect(progress).toHaveStyle({ width: '30%' });
  });
});
