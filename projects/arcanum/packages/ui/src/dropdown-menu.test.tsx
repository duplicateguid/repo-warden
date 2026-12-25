import { describe, it, expect, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuShortcut,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from './dropdown-menu';

describe('DropdownMenu', () => {
  it('opens menu content, renders subparts, and fires item selection', async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    const onCheckedChange = vi.fn();
    const onRadioChange = vi.fn();
    const onSelect = vi.fn();

    render(
      <DropdownMenu>
        <DropdownMenuTrigger>Actions</DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuLabel inset>Project actions</DropdownMenuLabel>
          <DropdownMenuGroup>
            <DropdownMenuItem inset onSelect={onSelect}>
              Open<DropdownMenuShortcut>⌘O</DropdownMenuShortcut>
            </DropdownMenuItem>
            <DropdownMenuItem variant="destructive">Delete</DropdownMenuItem>
            <DropdownMenuCheckboxItem checked onCheckedChange={onCheckedChange}>
              Show archived
            </DropdownMenuCheckboxItem>
            <DropdownMenuRadioGroup value="name" onValueChange={onRadioChange}>
              <DropdownMenuRadioItem value="name">Sort by name</DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuSub>
            <DropdownMenuSubTrigger onMouseEnter={onOpen}>More</DropdownMenuSubTrigger>
            <DropdownMenuSubContent>
              <DropdownMenuItem>Duplicate</DropdownMenuItem>
            </DropdownMenuSubContent>
          </DropdownMenuSub>
        </DropdownMenuContent>
      </DropdownMenu>,
    );

    await user.click(screen.getByRole('button', { name: /actions/i }));

    const menu = await screen.findByRole('menu');
    expect(menu).toHaveAttribute('data-slot', 'dropdown-menu-content');
    expect(within(menu).getByText('Project actions')).toHaveAttribute('data-slot', 'dropdown-menu-label');
    expect(within(menu).getByText('⌘O')).toHaveAttribute('data-slot', 'dropdown-menu-shortcut');
    expect(within(menu).getByText('Delete')).toHaveAttribute('data-variant', 'destructive');

    await user.click(within(menu).getByText('Show archived'));
    expect(onCheckedChange).toHaveBeenCalledWith(false);

    await user.click(screen.getByRole('button', { name: /actions/i }));
    const reopened = await screen.findByRole('menu');
    await user.click(within(reopened).getByText('Sort by name'));
    expect(onRadioChange).toHaveBeenCalledWith('name');

    await user.click(screen.getByRole('button', { name: /actions/i }));
    const finalMenu = await screen.findByRole('menu');
    await user.hover(within(finalMenu).getByText('More'));
    expect(onOpen).toHaveBeenCalled();
    await user.click(within(finalMenu).getByText('Open'));
    expect(onSelect).toHaveBeenCalledTimes(1);
  }, 20000);
});
