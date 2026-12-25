import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { SeverityBadge, SeverityDot } from './SeverityBadge';
import type { Severity } from './types';

const severities: Severity[] = ['Critical', 'High', 'Medium', 'Low', 'Negligible', 'Unknown'];

afterEach(() => {
  vi.restoreAllMocks();
});

describe('SeverityBadge', () => {
  it.each(severities)('renders the full %s severity label with configured classes', (severity) => {
    render(<SeverityBadge severity={severity} />);

    const badge = screen.getByText(severity);
    expect(badge).toBeInTheDocument();
    expect(badge).toHaveClass('inline-flex', 'border');
  });

  it.each(severities)('renders compact %s severity using its initial', (severity) => {
    render(<SeverityBadge severity={severity} compact />);

    expect(screen.getByText(severity[0])).toBeInTheDocument();
  });
});

describe('SeverityDot', () => {
  it.each(severities)('renders a colored dot for %s severity', (severity) => {
    const { container } = render(<SeverityDot severity={severity} className="custom-dot" />);

    const dot = container.querySelector('span');
    expect(dot).toHaveClass('inline-block', 'rounded-full', 'custom-dot');
  });

  it('uses an empty extra class by default', () => {
    const { container } = render(<SeverityDot severity="Low" />);

    expect(container.querySelector('span')).toHaveClass('bg-[var(--arc-accent-blue)]');
  });
});
