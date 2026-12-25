import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { RadioGroup, RadioGroupItem } from './radio-group';

describe('RadioGroup', () => {
  it('renders group and item data slots with classes', () => {
    const { container } = render(
      <RadioGroup aria-label="Plan" className="gap-4">
        <RadioGroupItem value="free" aria-label="Free" className="border-primary" />
      </RadioGroup>,
    );

    const group = screen.getByRole('radiogroup', { name: 'Plan' });
    const item = screen.getByRole('radio', { name: 'Free' });
    expect(group).toHaveAttribute('data-slot', 'radio-group');
    expect(group).toHaveClass('grid', 'gap-4');
    expect(item).toHaveAttribute('data-slot', 'radio-group-item');
    expect(item).toHaveClass('aspect-square', 'size-4', 'border-primary');
    expect(container.querySelector('[data-slot="radio-group-indicator"]')).toBeNull();
  });

  it('supports uncontrolled default selection changes', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const { container } = render(
      <RadioGroup defaultValue="email" onValueChange={onValueChange} aria-label="Contact">
        <RadioGroupItem value="email" aria-label="Email" />
        <RadioGroupItem value="sms" aria-label="SMS" />
      </RadioGroup>,
    );

    expect(screen.getByRole('radio', { name: 'Email' })).toBeChecked();
    expect(container.querySelector('[data-slot="radio-group-indicator"]')).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'SMS' }));

    expect(screen.getByRole('radio', { name: 'SMS' })).toBeChecked();
    expect(onValueChange).toHaveBeenCalledWith('sms');
  });

  it('supports controlled value updates and disabled items', async () => {
    const user = userEvent.setup();
    const onDisabledValueChange = vi.fn();
    function Host() {
      const [value, setValue] = useState('small');
      return (
        <RadioGroup value={value} onValueChange={setValue} aria-label="Size">
          <RadioGroupItem value="small" aria-label="Small" />
          <RadioGroupItem value="large" aria-label="Large" />
        </RadioGroup>
      );
    }

    render(
      <>
        <Host />
        <RadioGroup onValueChange={onDisabledValueChange} aria-label="Disabled choices">
          <RadioGroupItem value="none" aria-label="None" disabled />
        </RadioGroup>
      </>,
    );

    await user.click(screen.getByRole('radio', { name: 'Large' }));
    await user.click(screen.getByRole('radio', { name: 'None' }));

    expect(screen.getByRole('radio', { name: 'Large' })).toBeChecked();
    expect(screen.getByRole('radio', { name: 'None' })).toBeDisabled();
    expect(onDisabledValueChange).not.toHaveBeenCalled();
  });
});
