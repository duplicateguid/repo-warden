import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { Surface } from './Surface';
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
