import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { RowActionButton, TERMINAL_ACTION } from './RowActionButton';

const TARGET = 'feat/kite';

describe('RowActionButton', () => {
  it('shows an icon action as its icon alone, with the label as name and tooltip', () => {
    const onClick = vi.fn();
    render(<RowActionButton {...TERMINAL_ACTION} target={TARGET} onClick={onClick} />);
    const button = screen.getByRole('button', { name: `Open terminal: ${TARGET}` });
    expect(button).toHaveAttribute('title', 'Open terminal');
    expect(button).toHaveTextContent('');
    expect(button.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    fireEvent.click(button);
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('shows any other action as text, and can be disabled', () => {
    render(<RowActionButton label="Remove" accent="red" target={TARGET} onClick={vi.fn()} disabled />);
    const button = screen.getByRole('button', { name: `Remove: ${TARGET}` });
    expect(button).toHaveTextContent('Remove');
    expect(button).not.toHaveAttribute('title');
    expect(button).toBeDisabled();
  });
});
