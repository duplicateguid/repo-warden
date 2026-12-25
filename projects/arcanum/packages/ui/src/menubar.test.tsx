import { describe, it, expect, vi } from 'vitest';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Menubar,
  MenubarCheckboxItem,
  MenubarContent,
  MenubarGroup,
  MenubarItem,
  MenubarLabel,
  MenubarMenu,
  MenubarRadioGroup,
  MenubarRadioItem,
  MenubarSeparator,
  MenubarShortcut,
  MenubarSub,
  MenubarSubContent,
  MenubarSubTrigger,
  MenubarTrigger,
} from './menubar';

describe('Menubar', () => {
  it('opens menu content, renders subparts, and fires item selection', async () => {
    const user = userEvent.setup();
    const onSelect = vi.fn();
    const onCheckedChange = vi.fn();
    const onRadioChange = vi.fn();
    const onSubHover = vi.fn();

    render(
      <Menubar>
        <MenubarMenu>
          <MenubarTrigger>File</MenubarTrigger>
          <MenubarContent>
            <MenubarLabel inset>File actions</MenubarLabel>
            <MenubarGroup>
              <MenubarItem inset onSelect={onSelect}>
                New file<MenubarShortcut>⌘N</MenubarShortcut>
              </MenubarItem>
              <MenubarItem variant="destructive">Discard</MenubarItem>
              <MenubarCheckboxItem checked onCheckedChange={onCheckedChange}>
                Auto save
              </MenubarCheckboxItem>
              <MenubarRadioGroup value="light" onValueChange={onRadioChange}>
                <MenubarRadioItem value="light">Light theme</MenubarRadioItem>
              </MenubarRadioGroup>
            </MenubarGroup>
            <MenubarSeparator />
            <MenubarSub>
              <MenubarSubTrigger onMouseEnter={onSubHover}>Export</MenubarSubTrigger>
              <MenubarSubContent>
                <MenubarItem>As PDF</MenubarItem>
              </MenubarSubContent>
            </MenubarSub>
          </MenubarContent>
        </MenubarMenu>
      </Menubar>,
    );

    await user.click(screen.getByRole('menuitem', { name: /file/i }));

    const menu = await screen.findByRole('menu');
    expect(menu).toHaveAttribute('data-slot', 'menubar-content');
    expect(within(menu).getByText('File actions')).toHaveAttribute('data-slot', 'menubar-label');
    expect(within(menu).getByText('⌘N')).toHaveAttribute('data-slot', 'menubar-shortcut');
    expect(within(menu).getByText('Discard')).toHaveAttribute('data-variant', 'destructive');

    await user.click(within(menu).getByText('Auto save'));
    expect(onCheckedChange).toHaveBeenCalledWith(false);

    await user.click(screen.getByRole('menuitem', { name: /file/i }));
    const reopened = await screen.findByRole('menu');
    await user.click(within(reopened).getByText('Light theme'));
    expect(onRadioChange).toHaveBeenCalledWith('light');

    await user.click(screen.getByRole('menuitem', { name: /file/i }));
    const finalMenu = await screen.findByRole('menu');
    await user.hover(within(finalMenu).getByText('Export'));
    expect(onSubHover).toHaveBeenCalled();
    await user.click(within(finalMenu).getByText('New file'));
    expect(onSelect).toHaveBeenCalledTimes(1);
  }, 20000);
});
