import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Checkbox } from './checkbox';

describe('Checkbox', () => {
  it('renders an unchecked checkbox with data slots and classes', () => {
    render(<Checkbox aria-label="Accept terms" className="mt-1" />);

    const checkbox = screen.getByRole('checkbox', { name: 'Accept terms' });
    expect(checkbox).toHaveAttribute('data-slot', 'checkbox');
    expect(checkbox).toHaveAttribute('data-state', 'unchecked');
    expect(checkbox).toHaveClass('peer', 'size-4', 'mt-1');
  });

  it('supports uncontrolled defaultChecked toggling', async () => {
    const user = userEvent.setup();
    const onCheckedChange = vi.fn();
    const { container } = render(<Checkbox defaultChecked aria-label="Subscribe" onCheckedChange={onCheckedChange} />);

    const checkbox = screen.getByRole('checkbox', { name: 'Subscribe' });
    expect(checkbox).toBeChecked();
    expect(container.querySelector('[data-slot="checkbox-indicator"]')).toBeInTheDocument();
    await user.click(checkbox);

    expect(checkbox).not.toBeChecked();
    expect(onCheckedChange).toHaveBeenCalledWith(false);
  });

  it('supports controlled checked state updates', async () => {
    const user = userEvent.setup();
    function Host() {
      const [checked, setChecked] = useState(false);
      return <Checkbox checked={checked} onCheckedChange={(value) => setChecked(value === true)} aria-label="Enabled" />;
    }

    render(<Host />);
    const checkbox = screen.getByRole('checkbox', { name: 'Enabled' });
    await user.click(checkbox);

    expect(checkbox).toBeChecked();
    expect(checkbox).toHaveAttribute('data-state', 'checked');
  });

  it('does not call handlers when disabled', async () => {
    const user = userEvent.setup();
    const onCheckedChange = vi.fn();
    render(<Checkbox disabled aria-label="Disabled" onCheckedChange={onCheckedChange} />);

    const checkbox = screen.getByRole('checkbox', { name: 'Disabled' });
    await user.click(checkbox);

    expect(checkbox).toBeDisabled();
    expect(onCheckedChange).not.toHaveBeenCalled();
  });
});
