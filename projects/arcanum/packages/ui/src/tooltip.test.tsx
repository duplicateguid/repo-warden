import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from './tooltip';

describe('Tooltip', () => {
  it('shows tooltip content on hover and hides on unhover', async () => {
    const user = userEvent.setup();

    render(
      <TooltipProvider delayDuration={0}>
        <Tooltip>
          <TooltipTrigger>Help</TooltipTrigger>
          <TooltipContent className="help-tooltip" sideOffset={6}>
            Helpful guidance
          </TooltipContent>
        </Tooltip>
      </TooltipProvider>,
    );

    await user.hover(screen.getByRole('button', { name: /help/i }));

    const tooltip = await screen.findByRole('tooltip');
    const content = document.querySelector('[data-slot="tooltip-content"]');
    expect(content).toHaveAttribute('data-slot', 'tooltip-content');
    expect(content).toHaveClass('help-tooltip');
    expect(tooltip).toHaveTextContent('Helpful guidance');

    await user.keyboard('{Escape}');
    expect(document.querySelector('[data-slot="tooltip-content"]')).not.toBeInTheDocument();
  }, 20000);
});
