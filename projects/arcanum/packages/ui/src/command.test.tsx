import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from './command';

describe('Command', () => {
  it('filters command items as the user types', async () => {
    const user = userEvent.setup();

    render(
      <Command>
        <CommandInput placeholder="Search commands" />
        <CommandList>
          <CommandEmpty>No commands found.</CommandEmpty>
          <CommandGroup heading="Navigation">
            <CommandItem value="open project">Open project<CommandShortcut>⌘O</CommandShortcut></CommandItem>
            <CommandItem value="close workspace">Close workspace</CommandItem>
          </CommandGroup>
          <CommandSeparator />
        </CommandList>
      </Command>,
    );

    expect(screen.getByText('Open project')).toHaveAttribute('data-slot', 'command-item');
    expect(screen.getByText('⌘O')).toHaveAttribute('data-slot', 'command-shortcut');

    await user.type(screen.getByPlaceholderText('Search commands'), 'open');

    expect(screen.getByText('Open project')).toBeInTheDocument();
    expect(screen.queryByText('Close workspace')).not.toBeInTheDocument();

    await user.clear(screen.getByPlaceholderText('Search commands'));
    await user.type(screen.getByPlaceholderText('Search commands'), 'missing');

    expect(await screen.findByText('No commands found.')).toHaveAttribute('data-slot', 'command-empty');
  }, 20000);

  it('renders command dialog with default accessible title and description', async () => {
    render(
      <CommandDialog open>
        <CommandInput placeholder="Search palette" />
        <CommandList>
          <CommandItem>Run build</CommandItem>
        </CommandList>
      </CommandDialog>,
    );

    expect(await screen.findByRole('dialog', { name: /command palette/i })).toBeInTheDocument();
    expect(screen.getByPlaceholderText('Search palette')).toHaveAttribute('data-slot', 'command-input');
    expect(screen.getByText('Run build')).toHaveAttribute('data-slot', 'command-item');
  }, 20000);
});
