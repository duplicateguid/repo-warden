import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { toggleVariants } from './toggle';
import { ToggleGroup, ToggleGroupItem } from './toggle-group';

describe('ToggleGroup', () => {
  it('renders group and item slots with context variants', () => {
    render(
      <ToggleGroup type="single" variant="outline" size="sm" aria-label="Text alignment">
        <ToggleGroupItem value="left" aria-label="Left">L</ToggleGroupItem>
        <ToggleGroupItem value="right" aria-label="Right">R</ToggleGroupItem>
      </ToggleGroup>,
    );

    const group = screen.getByRole('group', { name: 'Text alignment' });
    const left = screen.getByRole('radio', { name: 'Left' });
    expect(group).toHaveAttribute('data-slot', 'toggle-group');
    expect(group).toHaveAttribute('data-variant', 'outline');
    expect(group).toHaveAttribute('data-size', 'sm');
    expect(group).toHaveClass('group/toggle-group');
    expect(left).toHaveAttribute('data-slot', 'toggle-group-item');
    expect(left).toHaveAttribute('data-variant', 'outline');
    expect(left).toHaveClass('border', 'h-8', 'rounded-none');
    expect(toggleVariants({ variant: 'outline', size: 'sm' })).toContain('h-8');
  });

  it('uses item-level variants when no group context is provided', () => {
    render(
      <ToggleGroup type="single" aria-label="Spacing">
        <ToggleGroupItem value="compact" aria-label="Compact" variant="outline" size="lg" className="basis-1/2">
          Compact
        </ToggleGroupItem>
      </ToggleGroup>,
    );

    const item = screen.getByRole('radio', { name: 'Compact' });
    expect(item).toHaveAttribute('data-variant', 'outline');
    expect(item).toHaveAttribute('data-size', 'lg');
    expect(item).toHaveClass('h-10', 'basis-1/2');
  });

  it('supports uncontrolled selection changes', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    render(
      <ToggleGroup type="single" defaultValue="day" onValueChange={onValueChange} aria-label="Theme">
        <ToggleGroupItem value="day" aria-label="Day">Day</ToggleGroupItem>
        <ToggleGroupItem value="night" aria-label="Night">Night</ToggleGroupItem>
      </ToggleGroup>,
    );

    const night = screen.getByRole('radio', { name: 'Night' });
    expect(screen.getByRole('radio', { name: 'Day' })).toHaveAttribute('data-state', 'on');
    await user.click(night);

    expect(night).toHaveAttribute('data-state', 'on');
    expect(onValueChange).toHaveBeenCalledWith('night');
  });

  it('supports controlled selection updates and disabled items', async () => {
    const user = userEvent.setup();
    const onDisabledValueChange = vi.fn();
    function Host() {
      const [value, setValue] = useState('center');
      return (
        <ToggleGroup type="single" value={value} onValueChange={(next) => next && setValue(next)} aria-label="Align">
          <ToggleGroupItem value="center" aria-label="Center">Center</ToggleGroupItem>
          <ToggleGroupItem value="justify" aria-label="Justify">Justify</ToggleGroupItem>
        </ToggleGroup>
      );
    }

    render(
      <>
        <Host />
        <ToggleGroup type="single" onValueChange={onDisabledValueChange} aria-label="Disabled group">
          <ToggleGroupItem value="disabled" aria-label="Disabled item" disabled>Disabled</ToggleGroupItem>
        </ToggleGroup>
      </>,
    );

    await user.click(screen.getByRole('radio', { name: 'Justify' }));
    await user.click(screen.getByRole('radio', { name: 'Disabled item' }));

    expect(screen.getByRole('radio', { name: 'Justify' })).toHaveAttribute('data-state', 'on');
    expect(screen.getByRole('radio', { name: 'Disabled item' })).toBeDisabled();
    expect(onDisabledValueChange).not.toHaveBeenCalled();
  });
});
