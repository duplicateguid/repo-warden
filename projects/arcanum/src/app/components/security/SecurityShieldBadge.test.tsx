import { describe, expect, it, vi } from 'vitest';
import { render, screen, fireEvent } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { SecurityShieldBadge } from './SecurityShieldBadge';
import type { ScanSummary } from './types';

function makeSummary(overrides: Partial<ScanSummary> = {}): ScanSummary {
  return { critical: 0, high: 0, medium: 0, low: 0, negligible: 0, total: 0, ...overrides };
}

describe('SecurityShieldBadge', () => {
  it('renders nothing when there is no summary and no status', () => {
    const { container } = render(<SecurityShieldBadge />);
    expect(container.firstChild).toBeNull();
  });

  it('exposes the badge as a native, keyboard-focusable button', () => {
    render(<SecurityShieldBadge summary={makeSummary({ total: 3, high: 1 })} onClick={vi.fn()} />);
    const badge = screen.getByRole('button');
    expect(badge.tagName).toBe('BUTTON');
    expect(badge).toHaveAttribute('type', 'button');
  });

  it('invokes onClick when activated with the keyboard', async () => {
    const onClick = vi.fn();
    render(<SecurityShieldBadge summary={makeSummary({ total: 3, high: 1 })} onClick={onClick} />);
    screen.getByRole('button').focus();
    await userEvent.keyboard('{Enter}');
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it('invokes onClick when activated with the Space key on a failed scan', async () => {
    const onClick = vi.fn();
    render(<SecurityShieldBadge status="failed" onClick={onClick} />);
    screen.getByRole('button').focus();
    await userEvent.keyboard('[Space]');
    expect(onClick).toHaveBeenCalledTimes(1);
  });

  it('still invokes onClick on mouse click', () => {
    const onClick = vi.fn();
    render(<SecurityShieldBadge status="scanning" onClick={onClick} />);
    fireEvent.click(screen.getByRole('button'));
    expect(onClick).toHaveBeenCalledTimes(1);
  });
});
