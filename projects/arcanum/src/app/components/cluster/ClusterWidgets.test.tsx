import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HeroBanner } from './ClusterWidgets';
import type { ClusterHealthResponse } from './types';

function makeHealth(overrides: Partial<ClusterHealthResponse> = {}): ClusterHealthResponse {
  return {
    available: true,
    nodes: { total: 3, ready: 3 },
    pods: { running: 10, pending: 0, failed: 0, total: 10 },
    ...overrides,
  };
}

describe('HeroBanner', () => {
  it('is non-interactive when the cluster is healthy', () => {
    render(<HeroBanner health={makeHealth()} onNavigate={vi.fn()} />);
    const banner = screen.getByText('All systems healthy').closest('.mx-4') as HTMLElement;
    expect(screen.getByText('All systems healthy')).toBeInTheDocument();
    expect(screen.queryByRole('button')).toBeNull();
    expect(banner).toHaveClass('cursor-default');
    expect(banner).not.toHaveClass('cursor-pointer');
  });

  it('navigates to health when an unhealthy banner is clicked', async () => {
    const onNavigate = vi.fn();
    render(
      <HeroBanner
        health={makeHealth({ pods: { running: 9, pending: 0, failed: 1, total: 10 } })}
        onNavigate={onNavigate}
      />,
    );
    const banner = screen.getByRole('button');
    expect(banner).toHaveClass('cursor-pointer');
    await userEvent.click(banner);
    expect(onNavigate).toHaveBeenCalledWith('health');
  });

  it('navigates to health when activated with the keyboard', async () => {
    const onNavigate = vi.fn();
    render(
      <HeroBanner
        health={makeHealth({ pods: { running: 9, pending: 0, failed: 1, total: 10 } })}
        onNavigate={onNavigate}
      />,
    );
    const banner = screen.getByRole('button');
    banner.focus();
    await userEvent.keyboard('{Enter}');
    expect(onNavigate).toHaveBeenCalledWith('health');
  });
});
