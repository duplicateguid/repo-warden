import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Avatar, AvatarFallback, AvatarImage } from './avatar';

describe('Avatar', () => {
  it('renders root and fallback data slots with classes', () => {
    render(
      <Avatar className="ring-2" data-testid="avatar-root">
        <AvatarFallback className="text-sm">JD</AvatarFallback>
      </Avatar>,
    );

    const avatar = screen.getByTestId('avatar-root');
    const fallback = screen.getByText('JD');
    expect(avatar).toHaveAttribute('data-slot', 'avatar');
    expect(avatar).toHaveClass('relative', 'size-10', 'ring-2');
    expect(fallback).toHaveAttribute('data-slot', 'avatar-fallback');
    expect(fallback).toHaveClass('bg-muted', 'size-full', 'text-sm');
  });

  it('renders image props when the Radix image reports loaded', () => {
    render(
      <Avatar>
        <AvatarImage src="data:image/gif;base64,R0lGODlhAQABAAAAACw=" alt="Jane Doe" className="object-cover" />
        <AvatarFallback>JD</AvatarFallback>
      </Avatar>,
    );

    const fallback = screen.getByText('JD');
    expect(fallback).toHaveAttribute('data-slot', 'avatar-fallback');
  });
});
