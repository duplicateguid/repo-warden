import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from './sheet';

describe('Sheet', () => {
  it('opens from the trigger, renders side/floating attrs, and closes', async () => {
    const user = userEvent.setup();

    render(
      <Sheet>
        <SheetTrigger>Open sheet</SheetTrigger>
        <SheetContent side="left" floating className="floating-sheet">
          <SheetHeader>
            <SheetTitle>Filters</SheetTitle>
            <SheetDescription>Choose active filters.</SheetDescription>
          </SheetHeader>
          <div>Filter body</div>
          <SheetFooter>
            <SheetClose>Apply filters</SheetClose>
          </SheetFooter>
        </SheetContent>
      </Sheet>,
    );

    await user.click(screen.getByRole('button', { name: /open sheet/i }));

    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveAttribute('data-slot', 'sheet-content');
    expect(dialog).toHaveAttribute('data-side', 'left');
    expect(dialog).toHaveAttribute('data-floating', '');
    expect(dialog).toHaveClass('floating-sheet');
    expect(screen.getByText('Filters')).toHaveAttribute('data-slot', 'sheet-title');

    await user.click(screen.getByRole('button', { name: /apply filters/i }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  }, 20000);

  it('renders remaining side variants while controlled open', () => {
    const { rerender } = render(
      <Sheet open>
        <SheetContent side="top">
          <SheetTitle>Top sheet</SheetTitle>
          <SheetDescription>Top description</SheetDescription>
        </SheetContent>
      </Sheet>,
    );

    expect(screen.getByRole('dialog')).toHaveAttribute('data-side', 'top');

    rerender(
      <Sheet open>
        <SheetContent side="bottom">
          <SheetTitle>Bottom sheet</SheetTitle>
          <SheetDescription>Bottom description</SheetDescription>
        </SheetContent>
      </Sheet>,
    );

    expect(screen.getByRole('dialog')).toHaveAttribute('data-side', 'bottom');
  }, 20000);
});
