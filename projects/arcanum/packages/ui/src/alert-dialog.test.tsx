import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from './alert-dialog';

describe('AlertDialog', () => {
  it('opens alert content and invokes the action before closing', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();

    render(
      <AlertDialog>
        <AlertDialogTrigger>Delete project</AlertDialogTrigger>
        <AlertDialogContent className="danger-dialog">
          <AlertDialogHeader>
            <AlertDialogTitle>Delete project?</AlertDialogTitle>
            <AlertDialogDescription>This cannot be undone.</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction onClick={onConfirm}>Delete</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>,
    );

    await user.click(screen.getByRole('button', { name: /delete project/i }));

    const alertDialog = await screen.findByRole('alertdialog', { name: /delete project/i });
    expect(alertDialog).toHaveAttribute('data-slot', 'alert-dialog-content');
    expect(alertDialog).toHaveClass('danger-dialog');
    expect(screen.getByText('This cannot be undone.')).toHaveAttribute('data-slot', 'alert-dialog-description');

    await user.click(screen.getByRole('button', { name: /^delete$/i }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('alertdialog', { name: /delete project/i })).not.toBeInTheDocument();
  }, 20000);

  it('closes via cancel', async () => {
    const user = userEvent.setup();

    render(
      <AlertDialog>
        <AlertDialogTrigger>Open confirm</AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogTitle>Confirm action</AlertDialogTitle>
          <AlertDialogDescription>Choose a response.</AlertDialogDescription>
          <AlertDialogCancel>Never mind</AlertDialogCancel>
        </AlertDialogContent>
      </AlertDialog>,
    );

    await user.click(screen.getByRole('button', { name: /open confirm/i }));
    expect(await screen.findByRole('alertdialog', { name: /confirm action/i })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /never mind/i }));
    expect(screen.queryByRole('alertdialog', { name: /confirm action/i })).not.toBeInTheDocument();
  }, 20000);
});
