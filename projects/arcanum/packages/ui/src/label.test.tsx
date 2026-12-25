import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Label } from './label';
import { Input } from './input';

describe('Label', () => {
  it('renders a label with default classes and data slot', () => {
    render(<Label htmlFor="email">Email</Label>);

    const label = screen.getByText('Email');
    expect(label).toHaveAttribute('data-slot', 'label');
    expect(label).toHaveAttribute('for', 'email');
    expect(label).toHaveClass('flex', 'items-center', 'font-medium');
  });

  it('merges custom classes and labels a form control accessibly', async () => {
    const user = userEvent.setup();
    render(
      <div>
        <Label htmlFor="name" className="text-primary">Name</Label>
        <Input id="name" />
      </div>,
    );

    const input = screen.getByRole('textbox', { name: 'Name' });
    await user.type(input, 'Grace');

    expect(screen.getByText('Name')).toHaveClass('text-primary');
    expect(input).toHaveValue('Grace');
  });
});
