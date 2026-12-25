import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { SecurityShieldBadge } from './SecurityShieldBadge';
import type { ScanSummary } from './types';

function makeSummary(overrides: Partial<ScanSummary> = {}): ScanSummary {
  return { critical: 0, high: 0, medium: 0, low: 0, negligible: 0, total: 0, ...overrides };
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('SecurityShieldBadge severity branches', () => {
  it('renders in-progress state for build status', () => {
    render(<SecurityShieldBadge status="building" />);

    expect(screen.getByRole('button', { name: '...' })).toHaveAttribute('title', 'Security scan in progress');
  });

  it('summarizes critical and high findings together', () => {
    render(<SecurityShieldBadge summary={makeSummary({ critical: 2, high: 3, total: 5 })} />);

    expect(screen.getByRole('button')).toHaveTextContent('2C 3H');
  });

  it('summarizes high findings without critical findings', () => {
    render(<SecurityShieldBadge summary={makeSummary({ high: 1, total: 1 })} />);

    expect(screen.getByRole('button')).toHaveTextContent('1H');
  });

  it('summarizes medium findings when there are no higher severities', () => {
    render(<SecurityShieldBadge summary={makeSummary({ medium: 4, total: 4 })} />);

    expect(screen.getByRole('button')).toHaveTextContent('4M');
  });

  it('renders the passing check for low or negligible findings', () => {
    const { rerender } = render(<SecurityShieldBadge summary={makeSummary({ low: 2, total: 2 })} />);
    expect(screen.getByRole('button')).toHaveTextContent('✓');

    rerender(<SecurityShieldBadge summary={makeSummary({ negligible: 1, total: 1 })} />);
    expect(screen.getByRole('button')).toHaveTextContent('✓');
  });

  it('renders the passing check for an empty completed summary', () => {
    render(<SecurityShieldBadge summary={makeSummary()} />);

    expect(screen.getByRole('button')).toHaveTextContent('✓');
  });
});
