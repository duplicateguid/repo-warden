import { createRef } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Textarea } from './textarea';

describe('Textarea', () => {
  it('renders a textarea with default classes and data slot', () => {
    render(<Textarea aria-label="Notes" placeholder="Add notes" />);

    const textarea = screen.getByRole('textbox', { name: 'Notes' });
    expect(textarea).toHaveAttribute('data-slot', 'textarea');
    expect(textarea).toHaveAttribute('placeholder', 'Add notes');
    expect(textarea).toHaveClass('resize-none', 'min-h-16', 'bg-input-background');
  });

  it('forwards refs and merges custom invalid classes', () => {
    const ref = createRef<HTMLTextAreaElement>();
    render(<Textarea ref={ref} aria-label="Body" aria-invalid className="leading-7" />);

    expect(ref.current).toBe(screen.getByRole('textbox', { name: 'Body' }));
    expect(ref.current).toHaveClass('leading-7', 'aria-invalid:border-destructive');
  });

  it('accepts typed text and calls change handlers while supporting disabled', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <>
        <Textarea aria-label="Comment" onChange={onChange} />
        <Textarea aria-label="Locked" disabled />
      </>,
    );

    const textarea = screen.getByRole('textbox', { name: 'Comment' });
    await user.type(textarea, 'Hello');

    expect(textarea).toHaveValue('Hello');
    expect(onChange).toHaveBeenCalledTimes(5);
    expect(screen.getByRole('textbox', { name: 'Locked' })).toBeDisabled();
  });
});
