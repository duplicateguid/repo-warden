import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Alert, AlertDescription, AlertTitle } from './alert';

describe('Alert', () => {
  it('renders default alert title and description slots', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    render(
      <Alert className="custom-alert">
        <AlertTitle className="custom-title">Heads up</AlertTitle>
        <AlertDescription className="custom-description">
          <p>Default alert description</p>
          <button type="button" onClick={onClick}>Acknowledge</button>
        </AlertDescription>
      </Alert>,
    );

    expect(screen.getByRole('alert')).toHaveAttribute('data-slot', 'alert');
    expect(screen.getByRole('alert')).toHaveClass('bg-card', 'custom-alert');
    expect(screen.getByText('Heads up')).toHaveAttribute('data-slot', 'alert-title');
    expect(screen.getByText('Heads up')).toHaveClass('font-medium', 'custom-title');
    expect(screen.getByText('Default alert description').parentElement).toHaveAttribute('data-slot', 'alert-description');
    expect(screen.getByText('Default alert description').parentElement).toHaveClass('custom-description');

    await user.click(screen.getByRole('button', { name: 'Acknowledge' }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('renders destructive variant classes', () => {
    render(
      <Alert variant="destructive">
        <AlertTitle>Deletion failed</AlertTitle>
        <AlertDescription>Try again later.</AlertDescription>
      </Alert>,
    );

    expect(screen.getByRole('alert')).toHaveClass('text-destructive');
    expect(screen.getByText('Deletion failed')).toHaveAttribute('data-slot', 'alert-title');
    expect(screen.getByText('Try again later.')).toHaveAttribute('data-slot', 'alert-description');
  });
});
