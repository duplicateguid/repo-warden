import { describe, it, expect } from 'vitest';
import { repoGridColumnsClass } from './RepositoriesView';
import type { WorkspaceWidth } from '../lib/fonts';

describe('repoGridColumnsClass', () => {
  it.each<[WorkspaceWidth, string]>([
    ['compact', '2xl:grid-cols-4'],
    ['comfortable', '2xl:grid-cols-4'],
    ['wide', '2xl:grid-cols-5'],
    ['extra-wide', '2xl:grid-cols-5'],
  ])('uses the right 2xl column count for the %s preset', (width, expectedColumns) => {
    expect(repoGridColumnsClass(width)).toContain(expectedColumns);
  });

  it('keeps the shared responsive ladder for every preset', () => {
    const widths: WorkspaceWidth[] = ['compact', 'comfortable', 'wide', 'extra-wide'];
    for (const width of widths) {
      const cls = repoGridColumnsClass(width);
      expect(cls).toContain('grid-cols-1');
      expect(cls).toContain('md:grid-cols-2');
      expect(cls).toContain('xl:grid-cols-3');
    }
  });

  it.each<[WorkspaceWidth]>([['comfortable'], ['extra-wide']])('fits as many 14rem tarot cards as the row allows at the %s preset', (width) => {
    const cls = repoGridColumnsClass(width, 'tarot');
    expect(cls).toContain('grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]');
    expect(cls).not.toContain('2xl:grid-cols');
  });

  it('never emits both a 4- and 5-column 2xl class', () => {
    const wide = repoGridColumnsClass('wide');
    expect(wide).toContain('2xl:grid-cols-5');
    expect(wide).not.toContain('2xl:grid-cols-4');
  });
});
