import { describe, it, expect, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from './select';

describe('Select', () => {
  it('opens options and calls onValueChange when an option is chosen', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();

    render(
      <Select onValueChange={onValueChange}>
        <SelectTrigger aria-label="Fruit" className="fruit-trigger" size="sm">
          <SelectValue placeholder="Choose fruit" />
        </SelectTrigger>
        <SelectContent className="fruit-content" position="item-aligned">
          <SelectGroup>
            <SelectLabel>Fruit</SelectLabel>
            <SelectItem value="apple">Apple</SelectItem>
            <SelectItem value="orange">Orange</SelectItem>
          </SelectGroup>
          <SelectSeparator />
        </SelectContent>
      </Select>,
    );

    const trigger = screen.getByRole('combobox', { name: /fruit/i });
    expect(trigger).toHaveAttribute('data-slot', 'select-trigger');
    expect(trigger).toHaveAttribute('data-size', 'sm');
    expect(trigger).toHaveClass('fruit-trigger');

    await user.click(trigger);

    const listbox = await screen.findByRole('listbox');
    expect(listbox).toHaveAttribute('data-slot', 'select-content');
    expect(listbox).toHaveClass('fruit-content');
    expect(within(listbox).getByText('Fruit')).toHaveAttribute('data-slot', 'select-label');

    await user.click(within(listbox).getByRole('option', { name: /orange/i }));
    expect(onValueChange).toHaveBeenCalledWith('orange');
  }, 20000);
});
