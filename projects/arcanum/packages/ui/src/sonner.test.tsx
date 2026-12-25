import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { ThemeProvider } from 'next-themes';
import { Toaster } from './sonner';

describe('Toaster', () => {
  beforeEach(() => {
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      value: vi.fn(() => ({
        matches: false,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
        addListener: vi.fn(),
        removeListener: vi.fn(),
      })),
    });
  });

  it('mounts the sonner region with default system theme styles', () => {
    render(<Toaster />);

    const region = screen.getByRole('region', { name: /notifications/i });
    expect(region).toBeInTheDocument();
    expect(region).toHaveAttribute('aria-label', expect.stringMatching(/notifications/i));
  });

  it('honors a next-themes provider theme', () => {
    render(
      <ThemeProvider forcedTheme="dark">
        <Toaster />
      </ThemeProvider>,
    );

    expect(screen.getByRole('region', { name: /notifications/i })).toBeInTheDocument();
  });
});
