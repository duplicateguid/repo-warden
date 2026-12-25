import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from './dialog';

describe('Dialog', () => {
  it('opens portal content and closes from an explicit close control', async () => {
    const user = userEvent.setup();

    render(
      <Dialog>
        <DialogTrigger>Open dialog</DialogTrigger>
        <DialogContent className="custom-dialog">
          <DialogHeader>
            <DialogTitle>Account settings</DialogTitle>
            <DialogDescription>Update your profile details.</DialogDescription>
          </DialogHeader>
          <p>Dialog body</p>
          <DialogFooter>
            <DialogClose>Done</DialogClose>
          </DialogFooter>
        </DialogContent>
      </Dialog>,
    );

    await user.click(screen.getByRole('button', { name: /open dialog/i }));

    const dialog = await screen.findByRole('dialog', { name: /account settings/i });
    expect(dialog).toHaveAttribute('data-slot', 'dialog-content');
    expect(dialog).toHaveClass('custom-dialog');
    expect(screen.getByText('Update your profile details.')).toHaveAttribute('data-slot', 'dialog-description');

    await user.click(screen.getByRole('button', { name: /done/i }));
    expect(screen.queryByRole('dialog', { name: /account settings/i })).not.toBeInTheDocument();
  }, 20000);
});
