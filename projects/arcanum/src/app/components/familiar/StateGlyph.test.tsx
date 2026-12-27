import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { WORKTREE_STATES } from '../../api/client';
import { GLYPH_SIZE, StateGlyph } from './StateGlyph';
import { STATE_META } from './stateMeta';

describe('StateGlyph', () => {
  it.each(WORKTREE_STATES)('names %s and paints it in its theme colour', (state) => {
    render(<StateGlyph state={state} className="extra" />);
    const glyph = screen.getByRole('img', { name: STATE_META[state].label });
    expect(glyph).toHaveAttribute('data-state', state);
    expect(glyph).toHaveAttribute('width', String(GLYPH_SIZE));
    expect(glyph).toHaveAttribute('height', String(GLYPH_SIZE));
    expect(glyph).toHaveClass('shrink-0', 'extra');
    expect(glyph.getAttribute('style')).toContain(`var(${STATE_META[state].colorVar})`);
  });

  it('draws a different shape for every state', () => {
    const shapes = WORKTREE_STATES.map((state) => render(<StateGlyph state={state} />).container.querySelector('svg')!.innerHTML);
    expect(new Set(shapes).size).toBe(WORKTREE_STATES.length);
  });
});
