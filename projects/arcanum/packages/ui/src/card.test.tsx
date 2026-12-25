import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from './card';

describe('Card', () => {
  it('renders every card sub-component with merged classes and data slots', async () => {
    const user = userEvent.setup();
    const onAction = vi.fn();
    const { container } = render(
      <Card className="custom-card" data-testid="card">
        <CardHeader className="border-b custom-header">
          <CardTitle className="custom-title">Project status</CardTitle>
          <CardDescription className="custom-description">
            Updated moments ago
          </CardDescription>
          <CardAction className="custom-action">
            <button type="button" onClick={onAction}>Refresh</button>
          </CardAction>
        </CardHeader>
        <CardContent className="custom-content">Coverage is healthy.</CardContent>
        <CardFooter className="border-t custom-footer">Footer actions</CardFooter>
      </Card>,
    );

    expect(screen.getByTestId('card')).toHaveAttribute('data-slot', 'card');
    expect(screen.getByTestId('card')).toHaveClass('bg-card', 'rounded-xl', 'custom-card');
    expect(container.querySelector('[data-slot="card-header"]')).toHaveClass('grid', 'custom-header');
    expect(screen.getByRole('heading', { level: 4, name: 'Project status' })).toHaveAttribute('data-slot', 'card-title');
    expect(screen.getByText('Updated moments ago')).toHaveAttribute('data-slot', 'card-description');
    expect(container.querySelector('[data-slot="card-action"]')).toHaveClass('justify-self-end', 'custom-action');
    expect(screen.getByText('Coverage is healthy.')).toHaveAttribute('data-slot', 'card-content');
    expect(screen.getByText('Footer actions')).toHaveAttribute('data-slot', 'card-footer');

    await user.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(onAction).toHaveBeenCalledOnce();
  });
});
