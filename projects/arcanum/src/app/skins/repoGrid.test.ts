// @vitest-environment node
import { describe, expect, it } from 'vitest';
import type { WorkspaceWidth } from '../lib/fonts';
import { SKINS } from './registry';
import { ledgerRepoGrid, tarotRepoGrid } from './repoGrid';

const WIDTHS: WorkspaceWidth[] = ['compact', 'comfortable', 'wide', 'extra-wide'];
const FOUR = '2xl:grid-cols-4';
const FIVE = '2xl:grid-cols-5';

describe('ledgerRepoGrid', () => {
  it.each<[WorkspaceWidth, string, string]>([
    ['compact', FOUR, FIVE],
    ['comfortable', FOUR, FIVE],
    ['wide', FIVE, FOUR],
    ['extra-wide', FIVE, FOUR],
  ])('uses the right 2xl column count for the %s preset', (width, expected, other) => {
    const cls = ledgerRepoGrid(width);
    expect(cls).toContain(expected);
    expect(cls).not.toContain(other);
  });

  it.each(WIDTHS)('keeps the shared responsive ladder for the %s preset', (width) => {
    const cls = ledgerRepoGrid(width);
    expect(cls).toContain('grid-cols-1');
    expect(cls).toContain('md:grid-cols-2');
    expect(cls).toContain('xl:grid-cols-3');
  });
});

describe('tarotRepoGrid', () => {
  it('fits as many 14rem cards as the row allows', () => {
    expect(tarotRepoGrid()).toContain('grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]');
    expect(tarotRepoGrid()).not.toContain('2xl:grid-cols');
  });
});

describe('skin repository grids', () => {
  it('pairs each skin with its grid', () => {
    expect(SKINS.ledger.repoGrid).toBe(ledgerRepoGrid);
    expect(SKINS.tarot.repoGrid).toBe(tarotRepoGrid);
  });
});
