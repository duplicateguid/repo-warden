import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Progress } from './progress';

describe('Progress', () => {
  it('renders progress root and indicator for a numeric value', () => {
    const { container } = render(<Progress value={35} aria-label="Upload" className="h-3" />);

    const progress = screen.getByRole('progressbar', { name: 'Upload' });
    const indicator = container.querySelector('[data-slot="progress-indicator"]');
    expect(progress).toHaveAttribute('data-slot', 'progress');
    expect(progress).not.toHaveAttribute('aria-valuenow');
    expect(progress).toHaveClass('bg-primary/20', 'h-3');
    expect(indicator).toHaveClass('bg-primary', 'transition-all');
    expect(indicator).toHaveStyle({ transform: 'translateX(-65%)' });
  });

  it('falls back to zero transform when value is nullish', () => {
    const { container } = render(<Progress aria-label="Empty" value={null} />);

    expect(screen.getByRole('progressbar', { name: 'Empty' })).not.toHaveAttribute('aria-valuenow');
    expect(container.querySelector('[data-slot="progress-indicator"]')).toHaveStyle({ transform: 'translateX(-100%)' });
  });
});
