import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Switch } from './switch';

describe('Switch', () => {
  it('renders an unchecked switch with thumb slot and classes', () => {
    const { container } = render(<Switch aria-label="Notifications" className="self-start" />);

    const control = screen.getByRole('switch', { name: 'Notifications' });
    expect(control).toHaveAttribute('data-slot', 'switch');
    expect(control).toHaveAttribute('data-state', 'unchecked');
    expect(control).toHaveClass('peer', 'inline-flex', 'self-start');
    expect(container.querySelector('[data-slot="switch-thumb"]')).toBeInTheDocument();
  });

  it('supports uncontrolled defaultChecked toggling', async () => {
    const user = userEvent.setup();
    const onCheckedChange = vi.fn();
    render(<Switch defaultChecked aria-label="Airplane mode" onCheckedChange={onCheckedChange} />);

    const control = screen.getByRole('switch', { name: 'Airplane mode' });
    expect(control).toBeChecked();
    await user.click(control);

    expect(control).not.toBeChecked();
    expect(onCheckedChange).toHaveBeenCalledWith(false);
  });

  it('supports controlled checked state updates', async () => {
    const user = userEvent.setup();
    function Host() {
      const [checked, setChecked] = useState(false);
      return <Switch checked={checked} onCheckedChange={setChecked} aria-label="Sync" />;
    }

    render(<Host />);
    const control = screen.getByRole('switch', { name: 'Sync' });
    await user.click(control);

    expect(control).toBeChecked();
    expect(control).toHaveAttribute('data-state', 'checked');
  });

  it('does not call handlers when disabled', async () => {
    const user = userEvent.setup();
    const onCheckedChange = vi.fn();
    render(<Switch disabled aria-label="Disabled switch" onCheckedChange={onCheckedChange} />);

    await user.click(screen.getByRole('switch', { name: 'Disabled switch' }));

    expect(screen.getByRole('switch', { name: 'Disabled switch' })).toBeDisabled();
    expect(onCheckedChange).not.toHaveBeenCalled();
  });
});
