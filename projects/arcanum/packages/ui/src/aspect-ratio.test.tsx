import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { AspectRatio } from './aspect-ratio';

describe('AspectRatio', () => {
  it('renders children inside a data-slotted aspect-ratio root', () => {
    render(
      <AspectRatio ratio={16 / 9} className="overflow-hidden">
        <img src="/preview.png" alt="Preview" />
      </AspectRatio>,
    );

    const image = screen.getByRole('img', { name: 'Preview' });
    const root = image.closest('[data-slot="aspect-ratio"]');
    expect(root).toBeInTheDocument();
    expect(root).toHaveClass('overflow-hidden');
  });

  it('applies the requested ratio through Radix wrapper styles', () => {
    const { container } = render(<AspectRatio ratio={4 / 3}>Media</AspectRatio>);

    const root = container.querySelector('[data-slot="aspect-ratio"]');
    expect(root).toBeInTheDocument();
    expect(screen.getByText('Media')).toBeInTheDocument();
    expect((root as HTMLElement).style.position).toBe('absolute');
  });
});
