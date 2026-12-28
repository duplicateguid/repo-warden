import { cleanup, render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { DataTable } from '../../skins/primitives/DataTable';
import { glyphColumn, inStateColumn, nameColumn, ownerColumn, prColumn, type ColumnsSpec } from './columns';
import { NO_VALUE, ORIGIN_LABELS, STATE_META } from './stateMeta';

const NOW = Date.parse('2026-01-12T12:00:00Z');

const SPEC: ColumnsSpec<Familiar> = {
  state: (row) => row.state,
  name: {
    header: 'Session',
    primary: (row) => row.session?.name ?? row.worktree?.branch ?? '',
    secondary: (row) => ORIGIN_LABELS[row.origin],
  },
  owner: { header: 'Repository', value: (row) => row.repoName },
  since: (row) => row.stateSince,
  pr: (row) => row.pr,
  now: () => NOW,
};

const columnsOf = (spec: ColumnsSpec<Familiar>) => [glyphColumn(spec), nameColumn(spec), ownerColumn(spec), inStateColumn(spec), prColumn(spec)];

const [WAITING, BUSY] = FIXTURE_FAMILIARS.rows;
const DRAFT = FIXTURE_FAMILIARS.rows[2];

/** A row with nothing to show: no state, owner, time or pull request. */
const BARE: Familiar = { id: 'bare', state: 'parked', origin: 'user' };
const BARE_SPEC: ColumnsSpec<Familiar> = {
  ...SPEC,
  state: () => undefined,
  name: {
    header: 'Branch',
    primary: () => 'main',
    aheadBehind: () => undefined,
    leading: () => <input type="checkbox" aria-label="Select main" />,
  },
};

function renderRows(rows: Familiar[], spec: ColumnsSpec<Familiar> = SPEC) {
  render(<DataTable columns={columnsOf(spec)} rows={rows} rowKey={(row) => row.id} label="Worktrees" />);
  return screen.getAllByRole('row').slice(1).map((row) => within(row).getAllByRole('cell'));
}

describe('column builders', () => {
  it('grows only the name, and counts the time in state as a number', () => {
    const columns = columnsOf(SPEC);
    expect(columns.filter((column) => column.grow).map((column) => column.id)).toEqual(['name']);
    expect(columns.filter((column) => column.numeric).map((column) => column.id)).toEqual(['since']);
  });

  it('fills every cell of a row, with the full text as tooltips', () => {
    const [[glyph, name, owner, since, pr]] = renderRows([WAITING]);
    expect(within(glyph).getByRole('img', { name: STATE_META['needs-you'].label })).toBeInTheDocument();
    expect(glyph).toHaveAttribute('title', 'Needs you');
    expect(name).toHaveTextContent('Choose a default themeClaude desktop');
    expect(name).toHaveAttribute('title', 'Choose a default theme\nClaude desktop');
    expect(owner).toHaveTextContent('lantern-service');
    expect(owner).toHaveAttribute('title', 'lantern-service');
    expect(since).toHaveTextContent('3 min');
    expect(since.getAttribute('title')).toMatch(/^Since /);
    const link = within(pr).getByRole('link', { name: 'Pull request #12, open' });
    expect(link).toHaveAttribute('href', WAITING.pr!.url);
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('gives the name column a minimum width that a table can replace', () => {
    renderRows([WAITING]);
    expect(screen.getByRole('columnheader', { name: 'Session' }).firstElementChild).toHaveClass('min-w-[14rem]');
    cleanup();
    renderRows([WAITING], { ...SPEC, name: { ...SPEC.name, minWidth: 'min-w-[10rem]' } });
    expect(screen.getByRole('columnheader', { name: 'Session' }).firstElementChild).toHaveClass('min-w-[10rem]');
  });

  it('truncates only the line under the name at its start', () => {
    const [[, name, owner]] = renderRows([WAITING]);
    const location = within(name).getByText('Claude desktop');
    expect(location.tagName).toBe('BDI');
    expect(location).toHaveAttribute('dir', 'ltr');
    expect(location.parentElement).toHaveClass('truncate', 'text-left', '[direction:rtl]');
    expect(within(name).getByText('Choose a default theme')).not.toHaveClass('[direction:rtl]');
    expect(owner.querySelector('bdi')).toBeNull();
  });

  it('keeps a second line where there is no text, and marks a draft', () => {
    const rows = renderRows([BUSY, DRAFT], { ...SPEC, name: { ...SPEC.name, secondary: () => undefined } });
    const lines = rows[0][1].querySelectorAll('.arc-wt-lines > span > span');
    expect(lines).toHaveLength(2);
    expect(lines[1].textContent).toBe('\u00a0');
    expect(within(rows[1][4]).getByRole('link', { name: 'Pull request #9, open draft' })).toBeInTheDocument();
  });

  it('shows placeholders for a row with nothing to show', () => {
    const [[glyph, name, owner, since, pr]] = renderRows([BARE], BARE_SPEC);
    expect(within(glyph).queryByRole('img')).not.toBeInTheDocument();
    expect(glyph).not.toHaveAttribute('title');
    expect(within(name).getByRole('checkbox', { name: 'Select main' })).toBeInTheDocument();
    expect(name).toHaveAttribute('title', 'main');
    for (const cell of [owner, since, pr]) {
      expect(cell).toHaveTextContent(NO_VALUE);
      expect(cell).not.toHaveAttribute('title');
    }
  });

  it.each([
    { ahead: 4, behind: 2, text: '↑4 ↓2' },
    { ahead: 1, behind: 0, text: '↑1 ↓0' },
    { ahead: 0, behind: 3, text: '↑0 ↓3' },
  ])('shows $text after the name, never truncated', ({ ahead, behind, text }) => {
    const [[, name]] = renderRows([WAITING], { ...SPEC, name: { ...SPEC.name, aheadBehind: () => ({ ahead, behind }) } });
    const words = `${ahead} ahead, ${behind} behind`;
    const counts = within(name).getByRole('img', { name: words });
    expect(counts).toHaveTextContent(text);
    expect(counts).toHaveAttribute('title', words);
    expect(counts).toHaveClass('shrink-0');
    expect(counts.previousElementSibling).toHaveClass('truncate', 'min-w-0');
  });

  it('lets the counts give way first, then the mark before them, and never the one after', () => {
    const marks = () => ({ before: <i>before</i>, after: <i>after</i> });
    const [[, name]] = renderRows([WAITING], { ...SPEC, name: { ...SPEC.name, marks, aheadBehind: () => ({ ahead: 4, behind: 2 }) } });
    const text = within(name).getByText('Choose a default theme');
    // What does not fit beside the name's basis wraps out of the clipped line, the last first.
    expect(text).toHaveClass('basis-28', 'grow', 'max-w-max');
    const line = text.parentElement!;
    expect(line).toHaveClass('h-5', 'flex-wrap', 'overflow-clip');
    expect(Array.from(line.children, (child) => child.textContent)).toEqual(['Choose a default theme', 'before', '↑4 ↓2']);
    expect(line.nextElementSibling).toHaveTextContent('after');
  });

  it.each([undefined, { ahead: 0, behind: 0 }])('shows no counts for %o', (value) => {
    const [[, name]] = renderRows([WAITING], { ...SPEC, name: { ...SPEC.name, aheadBehind: () => value } });
    expect(within(name).queryByRole('img')).not.toBeInTheDocument();
  });
});
