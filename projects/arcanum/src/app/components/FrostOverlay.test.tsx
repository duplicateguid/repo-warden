import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { FrostOverlay } from './FrostOverlay';

describe('FrostOverlay', () => {
  it('draws a sheet, cracks and icicles that let the pointer through', () => {
    render(<FrostOverlay />);
    const overlay = screen.getByTestId('frost-overlay');
    expect(overlay).toHaveClass('pointer-events-none');
    expect(overlay).toHaveAttribute('aria-hidden', 'true');
    expect(overlay.querySelector('.arc-ice-sheet')).not.toBeNull();
    expect(overlay.querySelectorAll('.arc-ice-cracks path')).toHaveLength(3);
    expect(overlay.querySelector('.arc-icicles path')?.getAttribute('d')).toMatch(/^M0\.0 0L/);
  });
});
