import { afterEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { SeverityBadge } from './SeverityBadge';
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
