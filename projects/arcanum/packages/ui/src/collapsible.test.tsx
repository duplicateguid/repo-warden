import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from './collapsible';

describe('Collapsible', () => {
  it('toggles content open and closed with its trigger', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { container } = render(
      <Collapsible onOpenChange={onOpenChange}>
        <CollapsibleTrigger>Toggle release notes</CollapsibleTrigger>
        <CollapsibleContent>Hidden release notes</CollapsibleContent>
      </Collapsible>,
    );

    const trigger = screen.getByRole('button', { name: /toggle release notes/i });
    expect(container.querySelector('[data-slot="collapsible"]')).toBeInTheDocument();
    expect(trigger).toHaveAttribute('data-slot', 'collapsible-trigger');
    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Hidden release notes')).not.toBeInTheDocument();

    await user.click(trigger);

    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Hidden release notes')).toHaveAttribute('data-slot', 'collapsible-content');
    expect(onOpenChange).toHaveBeenLastCalledWith(true);

    await user.click(trigger);

    expect(trigger).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByText('Hidden release notes')).not.toBeInTheDocument();
    expect(onOpenChange).toHaveBeenLastCalledWith(false);
  });
});
