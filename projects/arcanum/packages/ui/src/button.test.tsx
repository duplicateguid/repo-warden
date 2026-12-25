import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Button, buttonVariants } from './button';

describe('Button', () => {
  it('renders a default button with its data slot and variant classes', () => {
    render(<Button>Save</Button>);

    const button = screen.getByRole('button', { name: 'Save' });
    expect(button).toHaveAttribute('data-slot', 'button');
    expect(button).toHaveClass('inline-flex', 'bg-primary', 'h-9');
    expect(buttonVariants()).toContain('bg-primary');
    expect(buttonVariants({ variant: 'outline', size: 'lg' })).toContain('border');
    expect(buttonVariants({ variant: 'outline', size: 'lg' })).toContain('h-10');
  });

  it('merges custom classes and supports destructive icon sizing variants', () => {
    render(<Button variant="destructive" size="icon" className="rounded-full" aria-label="Delete" />);

    const button = screen.getByRole('button', { name: 'Delete' });
    expect(button).toHaveClass('bg-destructive', 'size-9', 'rounded-full');
    expect(buttonVariants({ variant: 'ghost', size: 'sm', className: 'extra' })).toContain('extra');
    expect(buttonVariants({ variant: 'link' })).toContain('text-primary');
    expect(buttonVariants({ variant: 'secondary' })).toContain('bg-secondary');
  });

  it('renders as its child element when asChild is set', () => {
    render(
      <Button asChild variant="link">
        <a href="/settings">Settings</a>
      </Button>,
    );

    const link = screen.getByRole('link', { name: 'Settings' });
    expect(link).toHaveAttribute('href', '/settings');
    expect(link).toHaveAttribute('data-slot', 'button');
    expect(link).toHaveClass('text-primary');
  });

  it('handles clicks and suppresses disabled interactions', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    const onDisabledClick = vi.fn();
    render(
      <>
        <Button onClick={onClick}>Enabled</Button>
        <Button disabled onClick={onDisabledClick}>Disabled</Button>
      </>,
    );

    await user.click(screen.getByRole('button', { name: 'Enabled' }));
    await user.click(screen.getByRole('button', { name: 'Disabled' }));

    expect(onClick).toHaveBeenCalledTimes(1);
    expect(onDisabledClick).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Disabled' })).toBeDisabled();
  });
});
