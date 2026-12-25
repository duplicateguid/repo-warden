import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Badge, badgeVariants } from './badge';

describe('Badge', () => {
  it('renders default badge styles and data slot', () => {
    render(<Badge>Stable</Badge>);

    const badge = screen.getByText('Stable');
    expect(badge).toHaveAttribute('data-slot', 'badge');
    expect(badge).toHaveClass('inline-flex', 'bg-primary', 'text-primary-foreground');
    expect(badgeVariants()).toContain('bg-primary');
  });

  it('exercises all badge variants and custom classes', () => {
    expect(badgeVariants({ variant: 'secondary' })).toContain('bg-secondary');
    expect(badgeVariants({ variant: 'destructive' })).toContain('bg-destructive');
    expect(badgeVariants({ variant: 'outline' })).toContain('text-foreground');

    render(<Badge variant="outline" className="tracking-wide">Outlined</Badge>);

    expect(screen.getByText('Outlined')).toHaveClass('text-foreground', 'tracking-wide');
  });

  it('renders as its child element when asChild is set', () => {
    render(
      <Badge asChild variant="secondary">
        <a href="/releases">Release</a>
      </Badge>,
    );

    const link = screen.getByRole('link', { name: 'Release' });
    expect(link).toHaveAttribute('href', '/releases');
    expect(link).toHaveAttribute('data-slot', 'badge');
    expect(link).toHaveClass('bg-secondary');
  });
});
