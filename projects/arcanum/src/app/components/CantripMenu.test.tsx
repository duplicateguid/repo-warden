import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { CantripMenu } from './CantripMenu';

const { openPalette } = vi.hoisted(() => ({ openPalette: vi.fn() }));

vi.mock('../context/CantripPaletteContext', () => ({
  useCantripPalette: () => ({ openPalette }),
}));

describe('CantripMenu', () => {
  it('opens the palette on its own repository', async () => {
    render(<CantripMenu repoId="repo-1" repoName="acme" />);

    await userEvent.click(screen.getByRole('button', { name: 'Cantrips for acme' }));

    expect(openPalette).toHaveBeenCalledWith('repo-1');
  });
});
