import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Skeleton } from './skeleton';

describe('Skeleton', () => {
  it('renders a skeleton with default animation classes and data slot', () => {
    render(<Skeleton data-testid="loading-card" />);

    const skeleton = screen.getByTestId('loading-card');
    expect(skeleton).toHaveAttribute('data-slot', 'skeleton');
    expect(skeleton).toHaveClass('bg-accent', 'animate-pulse', 'rounded-md');
  });

  it('passes through custom classes and html attributes', () => {
    render(<Skeleton aria-label="Loading profile" className="h-8 w-8 rounded-full" />);

    const skeleton = screen.getByLabelText('Loading profile');
    expect(skeleton).toHaveClass('h-8', 'w-8', 'rounded-full');
  });
});
