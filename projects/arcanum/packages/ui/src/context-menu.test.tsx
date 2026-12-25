import { describe, it, expect, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  ContextMenu,
  ContextMenuCheckboxItem,
  ContextMenuContent,
  ContextMenuGroup,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuRadioGroup,
  ContextMenuRadioItem,
  ContextMenuSeparator,
  ContextMenuShortcut,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from './context-menu';

describe('ContextMenu', () => {
  it('opens on right click, renders subparts, and fires selection handlers', async () => {
    const user = userEvent.setup();
    const onSelect = vi.fn();
    const onCheckedChange = vi.fn();
    const onRadioChange = vi.fn();
    const onSubHover = vi.fn();

    render(
      <ContextMenu>
        <ContextMenuTrigger>Canvas area</ContextMenuTrigger>
        <ContextMenuContent>
          <ContextMenuLabel inset>Canvas actions</ContextMenuLabel>
          <ContextMenuGroup>
            <ContextMenuItem inset onSelect={onSelect}>
              Rename<ContextMenuShortcut>F2</ContextMenuShortcut>
            </ContextMenuItem>
            <ContextMenuItem variant="destructive">Remove</ContextMenuItem>
            <ContextMenuCheckboxItem checked onCheckedChange={onCheckedChange}>
              Snap to grid
            </ContextMenuCheckboxItem>
            <ContextMenuRadioGroup value="small" onValueChange={onRadioChange}>
              <ContextMenuRadioItem value="small">Small icons</ContextMenuRadioItem>
            </ContextMenuRadioGroup>
          </ContextMenuGroup>
          <ContextMenuSeparator />
          <ContextMenuSub>
            <ContextMenuSubTrigger onMouseEnter={onSubHover}>Arrange</ContextMenuSubTrigger>
            <ContextMenuSubContent>
              <ContextMenuItem>Bring forward</ContextMenuItem>
            </ContextMenuSubContent>
          </ContextMenuSub>
        </ContextMenuContent>
      </ContextMenu>,
    );

    await user.pointer({ target: screen.getByText('Canvas area'), keys: '[MouseRight]' });

    const menu = await screen.findByRole('menu');
    expect(menu).toHaveAttribute('data-slot', 'context-menu-content');
    expect(within(menu).getByText('Canvas actions')).toHaveAttribute('data-slot', 'context-menu-label');
    expect(within(menu).getByText('F2')).toHaveAttribute('data-slot', 'context-menu-shortcut');
    expect(within(menu).getByText('Remove')).toHaveAttribute('data-variant', 'destructive');

    await user.click(within(menu).getByText('Snap to grid'));
    expect(onCheckedChange).toHaveBeenCalledWith(false);

    await user.pointer({ target: screen.getByText('Canvas area'), keys: '[MouseRight]' });
    const reopened = await screen.findByRole('menu');
    await user.click(within(reopened).getByText('Small icons'));
    expect(onRadioChange).toHaveBeenCalledWith('small');

    await user.pointer({ target: screen.getByText('Canvas area'), keys: '[MouseRight]' });
    const finalMenu = await screen.findByRole('menu');
    await user.hover(within(finalMenu).getByText('Arrange'));
    expect(onSubHover).toHaveBeenCalled();
    await user.click(within(finalMenu).getByText('Rename'));
    expect(onSelect).toHaveBeenCalledTimes(1);
  }, 20000);
});
