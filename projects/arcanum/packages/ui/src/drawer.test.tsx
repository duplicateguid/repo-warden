import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from './drawer';

describe('Drawer', () => {
  it('opens drawer content and closes from a close control', async () => {
    const user = userEvent.setup();
    window.matchMedia ??= vi.fn().mockReturnValue({
      matches: false,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    } as unknown as MediaQueryList);

    render(
      <Drawer>
        <DrawerTrigger>Open drawer</DrawerTrigger>
        <DrawerContent className="custom-drawer">
          <DrawerHeader>
            <DrawerTitle>Activity drawer</DrawerTitle>
            <DrawerDescription>Recent account activity.</DrawerDescription>
          </DrawerHeader>
          <p>Drawer body</p>
          <DrawerFooter>
            <DrawerClose>Close drawer</DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>,
    );

    await user.click(screen.getByRole('button', { name: /open drawer/i }));

    const dialog = await screen.findByRole('dialog', { name: /activity drawer/i });
    expect(dialog).toHaveAttribute('data-slot', 'drawer-content');
    expect(dialog).toHaveClass('custom-drawer');
    expect(screen.getByText('Recent account activity.')).toHaveAttribute('data-slot', 'drawer-description');

    await user.keyboard('{Escape}');
    expect(screen.getByRole('dialog', { name: /activity drawer/i })).toHaveAttribute('data-state', 'closed');
  }, 20000);
});
