import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { DataTable } from '../../skins/primitives/DataTable';
import { familiarColumns, SESSION_KIND } from './familiarColumns';

const { rows } = FIXTURE_FAMILIARS;
const [waiting, onMain, , atRisk] = rows;

function cells(row: Familiar, wide = false) {
  render(<DataTable columns={familiarColumns(wide)} rows={[row]} rowKey={(each) => each.id} />);
  return within(screen.getAllByRole('row')[1]).getAllByRole('cell');
}

describe('familiarColumns', () => {
  it.each([
    { wide: false, want: ['glyph', 'name', 'owner', 'since', 'pr'] },
    { wide: true, want: ['glyph', 'name', 'owner', 'why', 'since', 'pr'] },
  ])('has $want when wide is $wide', ({ wide, want }) => {
    const columns = familiarColumns(wide);
    expect(columns.map((column) => column.id)).toEqual(want);
    expect(columns.filter((column) => column.grow).map((column) => column.id)).toEqual(['name']);
  });

  it.each([
    { wide: false, max: 'max-w-[7rem]' },
    { wide: true, max: 'max-w-[clamp(6rem,calc(100cqw-1070px),12rem)]' },
  ])('caps the repository at $max when wide is $wide', ({ wide, max }) => {
    expect(cells(waiting, wide)[2].firstElementChild).toHaveClass('truncate', max);
  });

  it('gives the reason two lines, as wide as the page allows', () => {
    expect(cells(waiting, true)[3].firstElementChild).toHaveClass('line-clamp-2', 'whitespace-normal', 'w-[min(16rem,19cqw)]');
  });

  it.each([
    { row: waiting, kind: SESSION_KIND.desktop },
    { row: onMain, kind: SESSION_KIND.terminal },
  ])('marks a $kind beside the name', ({ row, kind }) => {
    const [, name] = cells(row);
    expect(within(name).getByRole('img', { name: kind })).toHaveAttribute('title', kind);
  });

  it.each([
    { count: 3, words: '3 uncommitted files' },
    { count: 1, words: '1 uncommitted file' },
  ])('shows ±$count with the words for it', ({ count, words }) => {
    const [, name] = cells({ ...atRisk, worktree: { ...atRisk.worktree!, uncommittedChanges: count } });
    expect(within(name).getByRole('img', { name: words })).toHaveTextContent(`±${count}`);
    expect(within(name).getByRole('img', { name: '3 ahead, 14 behind' })).toHaveTextContent('↑3 ↓14');
    expect(within(name).queryByRole('img', { name: /session/ })).toBeNull();
  });

  it('shows no marks for a clean row without a session, and none without a worktree', () => {
    const [, name] = cells({ id: 'bare', state: 'parked', origin: 'user' });
    expect(within(name).queryByRole('img')).toBeNull();
  });
});
