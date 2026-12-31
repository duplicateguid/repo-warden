import { describe, expect, it } from 'vitest';
import type { InstructionsReport } from '../../api/client';
import { aboutTokens, filesOf, kindCounts, repoName, repoRows, shownSelection, userFileRows } from './instructionRows';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const ids = (report: InstructionsReport, kind: 'drift' | 'broken' | null = null) =>
  userFileRows(report, kind).map(({ file }) => file.id);

describe('instruction rows', () => {
  it('words tokens as an estimate and names a repository by its id at worst', () => {
    expect(aboutTokens(12345)).toBe('about 12,345');
    expect(repoName(TABLE_REPOS, 'kite')).toBe('Kite');
    expect(repoName(TABLE_REPOS, 'gone')).toBe('gone');
  });

  it('lists the kinds found, in the filter order, with how many', () => {
    const counts = kindCounts(TABLE_REPORT.findings.filter((finding) => finding.fileId === 'main'));
    expect(counts).toEqual([
      { kind: 'broken', count: 1 },
      { kind: 'weight', count: 2 },
    ]);
  });

  it.each([
    { kind: null, want: ['main', 'style'] },
    { kind: 'broken' as const, want: ['main'] },
    { kind: 'drift' as const, want: [] },
  ])('lists the user files for $kind, the most findings first', ({ kind, want }) => {
    expect(ids(TABLE_REPORT, kind)).toEqual(want);
  });

  it('sorts repositories by findings, then sessions, then name', () => {
    expect(repoRows(TABLE_REPORT, TABLE_REPOS, null).map((row) => row.name)).toEqual(['Kite', 'Busy', 'Anvil', 'Bare']);
  });

  it('counts the findings of a repository and of its files, and filters by kind', () => {
    const rows = repoRows(TABLE_REPORT, TABLE_REPOS, 'risk');
    expect(rows.map((row) => [row.name, row.findings.length])).toEqual([['Kite', 1]]);
  });

  it('leaves out a file the report lacks', () => {
    expect(filesOf(TABLE_REPORT, { ...TABLE_REPORT.repos[0], fileIds: ['nothing', 'kite-main'] })).toHaveLength(1);
  });

  it.each([
    { chosen: 'style', kind: null, want: 'style' },
    { chosen: null, kind: null, want: 'main' },
    { chosen: 'gone', kind: 'risk' as const, want: 'kite' },
    { chosen: 'style', kind: 'drift' as const, want: 'style' },
  ])('shows $want when $chosen is chosen under $kind', ({ chosen, kind, want }) => {
    expect(shownSelection(TABLE_REPORT, TABLE_REPOS, kind, chosen)).toBe(want);
  });
});
