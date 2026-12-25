import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Input } from './input';

describe('Input', () => {
  it('renders an input with default classes and data slot', () => {
    render(<Input aria-label="Email" placeholder="name@example.com" />);

    const input = screen.getByRole('textbox', { name: 'Email' });
    expect(input).toHaveAttribute('data-slot', 'input');
    expect(input).toHaveAttribute('placeholder', 'name@example.com');
    expect(input).toHaveClass('flex', 'h-9', 'rounded-md', 'bg-input-background');
  });

  it('passes through type, aria-invalid, and custom classes', () => {
    render(<Input aria-label="Password" type="password" aria-invalid className="font-mono" />);

    const input = screen.getByLabelText('Password');
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveClass('font-mono', 'aria-invalid:border-destructive');
  });

  it('updates value and invokes change handlers while respecting disabled state', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <>
        <Input aria-label="Name" onChange={onChange} />
        <Input aria-label="Disabled" disabled />
      </>,
    );

    const input = screen.getByRole('textbox', { name: 'Name' });
    await user.type(input, 'Ada');

    expect(input).toHaveValue('Ada');
    expect(onChange).toHaveBeenCalledTimes(3);
    expect(screen.getByRole('textbox', { name: 'Disabled' })).toBeDisabled();
  });
});
