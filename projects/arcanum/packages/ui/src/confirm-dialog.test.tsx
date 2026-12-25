import { describe, expect, it, vi } from 'vitest';
import { render, screen, act } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ConfirmDialog, useConfirmDialog } from './confirm-dialog';

describe('ConfirmDialog', () => {
  it('renders the default variant without the destructive icon', () => {
    render(
      <ConfirmDialog
        open
        onOpenChange={vi.fn()}
        title="Archive item"
        description="This keeps the item available later."
        onConfirm={vi.fn()}
      />,
    );

    expect(document.querySelector('[role="alertdialog"]')).toBeInTheDocument();
    expect(screen.getByText('Archive item').querySelector('svg')).toBeNull();
    expect(screen.getByText('Confirm')).toBeInTheDocument();
    expect(screen.getByText('Cancel')).toBeInTheDocument();
  });

  it('renders destructive styling and icon, and calls onConfirm', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    render(
      <ConfirmDialog
        open
        onOpenChange={vi.fn()}
        title="Delete item"
        description="This cannot be undone."
        confirmLabel="Delete"
        cancelLabel="Keep"
        variant="destructive"
        onConfirm={onConfirm}
      />,
    );

    const title = await screen.findByText('Delete item');
    expect(title.querySelector('svg')).not.toBeNull();
    await user.click(screen.getByText('Delete'));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });
});

describe('useConfirmDialog', () => {
  function Host({ expose }: { expose: (confirm: ReturnType<typeof useConfirmDialog>[1]) => void }) {
    const [dialog, confirm] = useConfirmDialog();
    expose(confirm);
    return <>{dialog}</>;
  }

  it('resolves true on confirm and false on cancel or close', async () => {
    const user = userEvent.setup();
    let confirm!: ReturnType<typeof useConfirmDialog>[1];
    render(<Host expose={(value) => { confirm = value; }} />);

    let confirmed!: Promise<boolean>;
    act(() => {
      confirmed = confirm({ title: 'Run action', description: 'Continue?' });
    });
    expect(await screen.findByText('Run action')).toBeInTheDocument();
    await user.click(screen.getByText('Confirm'));
    await expect(confirmed).resolves.toBe(true);

    let cancelled!: Promise<boolean>;
    act(() => {
      cancelled = confirm({ title: 'Cancel action', description: 'Stop?' });
    });
    expect(await screen.findByText('Cancel action')).toBeInTheDocument();
    await user.click(screen.getByText('Cancel'));
    await expect(cancelled).resolves.toBe(false);
  });
});
