import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Toggle, toggleVariants } from './toggle';

describe('Toggle', () => {
  it('renders with default variant classes and data slot', () => {
    render(<Toggle aria-label="Bold">B</Toggle>);

    const toggle = screen.getByRole('button', { name: 'Bold' });
    expect(toggle).toHaveAttribute('data-slot', 'toggle');
    expect(toggle).toHaveAttribute('data-state', 'off');
    expect(toggle).toHaveClass('inline-flex', 'bg-transparent', 'h-9');
    expect(toggleVariants()).toContain('bg-transparent');
  });

  it('exercises outline and size variants with custom classes', () => {
    render(<Toggle aria-label="Italic" variant="outline" size="lg" className="uppercase">I</Toggle>);

    const toggle = screen.getByRole('button', { name: 'Italic' });
    expect(toggle).toHaveClass('border', 'h-10', 'uppercase');
    expect(toggleVariants({ variant: 'outline', size: 'sm', className: 'extra' })).toContain('extra');
    expect(toggleVariants({ variant: 'outline', size: 'sm' })).toContain('h-8');
  });

  it('supports uncontrolled pressed toggling', async () => {
    const user = userEvent.setup();
    const onPressedChange = vi.fn();
    render(<Toggle defaultPressed aria-label="Pin" onPressedChange={onPressedChange}>Pin</Toggle>);

    const toggle = screen.getByRole('button', { name: 'Pin' });
    expect(toggle).toHaveAttribute('data-state', 'on');
    await user.click(toggle);

    expect(toggle).toHaveAttribute('data-state', 'off');
    expect(onPressedChange).toHaveBeenCalledWith(false);
  });

  it('supports controlled pressed updates and disabled state', async () => {
    const user = userEvent.setup();
    const onDisabledChange = vi.fn();
    function Host() {
      const [pressed, setPressed] = useState(false);
      return <Toggle pressed={pressed} onPressedChange={setPressed} aria-label="Favorite">Star</Toggle>;
    }

    render(
      <>
        <Host />
        <Toggle disabled aria-label="Disabled" onPressedChange={onDisabledChange}>Disabled</Toggle>
      </>,
    );

    const toggle = screen.getByRole('button', { name: 'Favorite' });
    await user.click(toggle);
    await user.click(screen.getByRole('button', { name: 'Disabled' }));

    expect(toggle).toHaveAttribute('data-state', 'on');
    expect(screen.getByRole('button', { name: 'Disabled' })).toBeDisabled();
    expect(onDisabledChange).not.toHaveBeenCalled();
  });
});
