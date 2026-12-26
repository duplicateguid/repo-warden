import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { renderUnderSkin } from './skinFixture';
import { OpenSurfaces, Surface } from './Surface';
import { SurfaceHeader } from './SurfaceHeader';

const TITLE = 'Usage';

describe('Surface', () => {
  it.each([
    ['section', undefined],
    ['div', 'div' as const],
  ])('renders a %s with the semantic class and the given props', (tag, as) => {
    render(
      <Surface as={as} className="p-3" data-testid="surface">
        body
      </Surface>,
    );
    const surface = screen.getByTestId('surface');
    expect(surface.tagName.toLowerCase()).toBe(tag);
    expect(surface).toHaveClass('arc-surface', 'p-3');
    expect(surface).toHaveTextContent('body');
  });
});

describe('Surface frame', () => {
  it.each([
    ['tarot' as const, 1],
    ['ledger' as const, 0],
  ])('under the %s skin draws %i frame, without corner ornaments', (skin, frames) => {
    renderUnderSkin(
      skin,
      <Surface data-testid="surface" className="space-y-2">
        body
      </Surface>,
    );
    expect(screen.queryAllByTestId('surface-frame')).toHaveLength(frames);
    expect(screen.queryAllByTestId('frame-corner')).toHaveLength(0);
  });

  it('keeps the frame out of the way of the content and lets a class reposition the panel', () => {
    renderUnderSkin(
      'tarot',
      <Surface data-testid="surface" className="absolute">
        body
      </Surface>,
    );
    const surface = screen.getByTestId('surface');
    expect(surface).toHaveClass('absolute');
    expect(surface).not.toHaveClass('relative');
    const frame = screen.getByTestId('surface-frame');
    expect(frame).toBe(surface.firstElementChild);
    expect(frame).toHaveAttribute('aria-hidden', 'true');
    expect(frame).toHaveClass('pointer-events-none', 'absolute', '!m-0');
  });
});

describe('OpenSurfaces', () => {
  it('draws a panel open on paper: no frame and no panel ground', () => {
    renderUnderSkin(
      'tarot',
      <OpenSurfaces>
        <Surface data-testid="surface">body</Surface>
      </OpenSurfaces>,
    );
    const surface = screen.getByTestId('surface');
    expect(surface).toHaveClass('arc-block');
    expect(surface).not.toHaveClass('arc-surface');
    expect(screen.queryByTestId('surface-frame')).not.toBeInTheDocument();
  });

  it('leaves a Ledger panel as it is', () => {
    renderUnderSkin(
      'ledger',
      <OpenSurfaces>
        <Surface data-testid="surface">body</Surface>
      </OpenSurfaces>,
    );
    expect(screen.getByTestId('surface')).toHaveClass('arc-surface');
  });
});

describe('SurfaceHeader', () => {
  it.each([
    [2, undefined],
    [3, 3 as const],
  ])('titles the surface with a level %i heading', (expected, level) => {
    render(<SurfaceHeader title={TITLE} level={level} />);
    expect(screen.getByRole('heading', { level: expected, name: TITLE })).toHaveClass('arc-surface-title');
  });

  it('places the actions beside the title', () => {
    render(<SurfaceHeader title={TITLE} className="mb-2" actions={<button type="button">Export</button>} />);
    const header = screen.getByRole('button', { name: 'Export' }).parentElement;
    expect(header).toHaveClass('arc-surface-header', 'mb-2');
    expect(header).toHaveTextContent(TITLE);
  });
});
