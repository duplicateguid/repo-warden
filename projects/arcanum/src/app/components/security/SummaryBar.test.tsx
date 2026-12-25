import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { SummaryBar } from './SummaryBar';
import type { ScanSummary, Severity } from './types';

function makeSummary(overrides: Partial<ScanSummary> = {}): ScanSummary {
  return { critical: 1, high: 2, medium: 3, low: 4, negligible: 5, total: 15, ...overrides };
}

const visibleSeverities: Array<{ severity: Severity; label: string; count: string }> = [
  { severity: 'Critical', label: 'Crit', count: '1' },
  { severity: 'High', label: 'High', count: '2' },
  { severity: 'Medium', label: 'Med', count: '3' },
  { severity: 'Low', label: 'Low', count: '4' },
  { severity: 'Negligible', label: 'Negl', count: '5' },
];

afterEach(() => {
  vi.restoreAllMocks();
});

describe('SummaryBar', () => {
  it('renders all severity buckets and total from the summary', () => {
    render(<SummaryBar summary={makeSummary()} />);

    for (const { label, count } of visibleSeverities) {
      const bucket = screen.getByText(label).closest('button');
      expect(bucket).toHaveTextContent(count);
      expect(bucket).toHaveTextContent(label);
    }
    expect(screen.getByText('Total: 15')).toBeInTheDocument();
  });

  it('calls back with the clicked severity and marks the active severity', async () => {
    const onSeverityClick = vi.fn();
    render(<SummaryBar summary={makeSummary()} onSeverityClick={onSeverityClick} activeSeverity="Medium" />);

    await userEvent.click(screen.getByText('Med'));

    expect(onSeverityClick).toHaveBeenCalledWith('Medium');
    expect(screen.getByText('Med').closest('button')).toHaveClass('ring-1');
  });

  it('renders zero-count buckets with muted styling and tolerates missing callbacks', async () => {
    render(<SummaryBar summary={makeSummary({ critical: 0, high: 0, medium: 0, low: 0, negligible: 0, total: 0 })} />);

    const critical = screen.getByText('Crit').closest('button');
    expect(critical).toHaveTextContent('0');
    expect(critical?.className).toContain('text-[var(--arc-text-muted)]/40');
    await userEvent.click(critical as HTMLElement);
    expect(screen.getByText('Total: 0')).toBeInTheDocument();
  });
});
