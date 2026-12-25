import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Popover, PopoverAnchor, PopoverContent, PopoverTrigger } from './popover';

describe('Popover', () => {
  it('opens anchored popover content and closes on escape', async () => {
    const user = userEvent.setup();

    render(
      <Popover>
        <PopoverAnchor data-testid="anchor">Anchor</PopoverAnchor>
        <PopoverTrigger>Show details</PopoverTrigger>
        <PopoverContent className="wide-popover" align="start" sideOffset={12}>
          Popover details
        </PopoverContent>
      </Popover>,
    );

    expect(screen.getByTestId('anchor')).toHaveAttribute('data-slot', 'popover-anchor');

    await user.click(screen.getByRole('button', { name: /show details/i }));

    const content = await screen.findByText('Popover details');
    expect(content).toHaveAttribute('data-slot', 'popover-content');
    expect(content).toHaveClass('wide-popover');

    await user.keyboard('{Escape}');
    expect(screen.queryByText('Popover details')).not.toBeInTheDocument();
  }, 20000);
});
