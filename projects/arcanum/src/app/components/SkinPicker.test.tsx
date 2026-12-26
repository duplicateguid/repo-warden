import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { SKINS } from '../skins/registry';
import { SkinPicker } from './SkinPicker';

const skins = Object.values(SKINS);

describe('SkinPicker', () => {
  it.each(skins)('presses only the $label card when it is selected', ({ id, label, description }) => {
    render(<SkinPicker ariaLabel="Style" selected={id} onSelect={vi.fn()} />);

    const pressed = screen.getAllByRole('button', { pressed: true });
    expect(pressed).toEqual([screen.getByRole('button', { name: label })]);
    expect(pressed[0]).toHaveAccessibleDescription(description);
  });

  it.each(skins)('reports $id when its card is clicked', async ({ id, label }) => {
    const onSelect = vi.fn();
    render(<SkinPicker ariaLabel="Style" selected="ledger" onSelect={onSelect} />);

    await userEvent.setup().click(screen.getByRole('button', { name: label }));

    expect(onSelect).toHaveBeenCalledWith(id);
  });

  it('draws a paper sample for the tall card only', () => {
    render(<SkinPicker ariaLabel="Style" selected="ledger" onSelect={vi.fn()} />);

    expect(screen.getByRole('button', { name: SKINS.tarot.label }).querySelector('.arc-paper')).not.toBeNull();
    expect(screen.getByRole('button', { name: SKINS.ledger.label }).querySelector('.arc-paper')).toBeNull();
  });

  it.each(skins)('draws the $label sample under its own skin, so its paper rules apply under either', ({ id, label }) => {
    render(<SkinPicker ariaLabel="Style" selected="ledger" onSelect={vi.fn()} />);

    expect(screen.getByRole('button', { name: label }).querySelector('[aria-hidden]')).toHaveAttribute('data-skin', id);
  });
});
