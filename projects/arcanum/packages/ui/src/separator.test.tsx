import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Separator } from './separator';

describe('Separator', () => {
  it('renders a decorative horizontal separator by default', () => {
    const { container } = render(<Separator className="my-4" />);

    const separator = container.querySelector('[data-slot="separator-root"]');
    expect(separator).toHaveAttribute('data-orientation', 'horizontal');
    expect(separator).toHaveClass('bg-border', 'data-[orientation=horizontal]:h-px', 'my-4');
    expect(screen.queryByRole('separator')).toBeNull();
  });

  it('renders an accessible vertical separator when not decorative', () => {
    render(<Separator decorative={false} orientation="vertical" aria-label="Resize divider" />);

    const separator = screen.getByRole('separator', { name: 'Resize divider' });
    expect(separator).toHaveAttribute('data-slot', 'separator-root');
    expect(separator).toHaveAttribute('data-orientation', 'vertical');
    expect(separator).toHaveAttribute('aria-orientation', 'vertical');
    expect(separator).toHaveClass('data-[orientation=vertical]:h-full', 'data-[orientation=vertical]:w-px');
  });
});
