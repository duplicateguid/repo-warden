import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HoverCard, HoverCardContent, HoverCardTrigger } from './hover-card';

describe('HoverCard', () => {
  it('opens on hover and hides when unhovered', async () => {
    const user = userEvent.setup();

    render(
      <HoverCard openDelay={0} closeDelay={0}>
        <HoverCardTrigger>Profile</HoverCardTrigger>
        <HoverCardContent className="profile-card" align="end" sideOffset={10}>
          Profile preview
        </HoverCardContent>
      </HoverCard>,
    );

    await user.hover(screen.getByText('Profile'));

    const content = await screen.findByText('Profile preview');
    expect(content).toHaveAttribute('data-slot', 'hover-card-content');
    expect(content).toHaveClass('profile-card');

    await user.unhover(screen.getByText('Profile'));
    expect(screen.queryByText('Profile preview')).not.toBeInTheDocument();
  }, 20000);
});
