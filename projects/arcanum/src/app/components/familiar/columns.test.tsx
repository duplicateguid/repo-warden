import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { DataTable } from '../../skins/primitives/DataTable';
import { worktreeColumns, type WorktreeColumnsSpec } from './columns';
import { NO_VALUE, ORIGIN_LABELS, STATE_META } from './stateMeta';

const NOW = Date.parse('2026-01-12T12:00:00Z');

const SPEC: WorktreeColumnsSpec<Familiar> = {
  state: (row) => row.state,
  name: {
    header: 'Session',
    primary: (row) => row.session?.name ?? row.worktree?.branch ?? '',
    secondary: (row) => ORIGIN_LABELS[row.origin],
  },
  owner: { header: 'Repository', value: (row) => row.repoName },
  stateDetail: (row) => row.session?.waitingFor,
  since: (row) => row.stateSince,
  pr: (row) => row.pr,
  actions: (row) => <button type="button">Terminal {row.id}</button>,
  now: () => NOW,
};

const [WAITING, BUSY] = FIXTURE_FAMILIARS.rows;
const DRAFT = FIXTURE_FAMILIARS.rows[2];

/** A row with nothing to show: no state, owner, time or pull request. */
const BARE: Familiar = { id: 'bare', state: 'parked', origin: 'user' };
const BARE_SPEC: WorktreeColumnsSpec<Familiar> = {
  ...SPEC,
  state: () => undefined,
  name: { header: 'Branch', primary: () => 'main', leading: () => <input type="checkbox" aria-label="Select main" /> },
  aheadBehind: () => undefined,
};

function renderRows(rows: Familiar[], spec: WorktreeColumnsSpec<Familiar> = SPEC) {
  render(<DataTable columns={worktreeColumns(spec)} rows={rows} rowKey={(row) => row.id} label="Worktrees" />);
  return screen.getAllByRole('row').slice(1).map((row) => within(row).getAllByRole('cell'));
}

describe('worktreeColumns', () => {
  it.each([
    ['without ahead / behind', SPEC, ['glyph', 'name', 'owner', 'state', 'since', 'pr', 'actions']],
    ['with ahead / behind', BARE_SPEC, ['glyph', 'name', 'owner', 'state', 'since', 'aheadBehind', 'pr', 'actions']],
  ])('keeps the column order %s', (_what, spec, ids) => {
    const columns = worktreeColumns(spec);
    expect(columns.map((column) => column.id)).toEqual(ids);
    expect(columns.filter((column) => column.grow).map((column) => column.id)).toEqual(['name']);
    expect(columns.filter((column) => column.numeric).map((column) => column.id)).toEqual(
      ids.filter((id) => id === 'since' || id === 'aheadBehind'),
    );
  });

  it('fills every cell of a row, with the full text as tooltips', () => {
    const [[glyph, name, owner, state, since, pr, actions]] = renderRows([WAITING]);
    expect(within(glyph).getByRole('img', { name: STATE_META['needs-you'].label })).toBeInTheDocument();
    expect(glyph).toHaveAttribute('title', 'Needs you');
    expect(name).toHaveTextContent('Choose a default themeClaude desktop');
    expect(name).toHaveAttribute('title', 'Choose a default theme\nClaude desktop');
    expect(owner).toHaveTextContent('lantern-service');
    expect(owner).toHaveAttribute('title', 'lantern-service');
    expect(state).toHaveAttribute('title', 'Needs you\npermission to run a command');
    expect(since).toHaveTextContent('3 min');
    expect(since.getAttribute('title')).toMatch(/^Since /);
    const link = within(pr).getByRole('link', { name: 'Pull request #12, open' });
    expect(link).toHaveAttribute('href', WAITING.pr!.url);
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(within(actions).getByRole('button')).toBeInTheDocument();
  });

  it('sizes the state and actions columns by their content', () => {
    const [[, , , state, , , actions]] = renderRows([WAITING]);
    expect(state.firstElementChild).toHaveClass('min-w-[10rem]', 'max-w-[16rem]');
    expect(actions.firstElementChild).toHaveClass('w-max', 'whitespace-nowrap');
    expect(actions.firstElementChild).not.toHaveClass('w-56');
  });

  it('narrows the name and state minimums of a compact table', () => {
    const [[, , , state]] = renderRows([WAITING], { ...SPEC, compact: true });
    expect(state.firstElementChild).toHaveClass('min-w-[8rem]', 'max-w-[11rem]');
    expect(screen.getByRole('columnheader', { name: 'Session' }).firstElementChild).toHaveClass('min-w-[8rem]');
  });

  it('truncates only the line under the name at its start', () => {
    const [[, name, , state]] = renderRows([WAITING]);
    const location = within(name).getByText('Claude desktop');
    expect(location.tagName).toBe('BDI');
    expect(location).toHaveAttribute('dir', 'ltr');
    expect(location.parentElement).toHaveClass('truncate', 'text-left', '[direction:rtl]');
    expect(within(name).getByText('Choose a default theme')).not.toHaveClass('[direction:rtl]');
    expect(state.querySelector('bdi')).toBeNull();
  });

  it('keeps a second line where there is no detail, and marks a draft', () => {
    const rows = renderRows([BUSY, DRAFT]);
    const lines = rows[0][3].querySelectorAll('.arc-wt-lines > span > span');
    expect(lines).toHaveLength(2);
    expect(lines[1].textContent).toBe('\u00a0');
    expect(within(rows[1][5]).getByRole('link', { name: 'Pull request #9, open draft' })).toBeInTheDocument();
  });

  it('shows placeholders for a row with nothing to show', () => {
    const [[glyph, name, owner, state, since, aheadBehind, pr]] = renderRows([BARE], BARE_SPEC);
    expect(within(glyph).queryByRole('img')).not.toBeInTheDocument();
    expect(glyph).not.toHaveAttribute('title');
    expect(within(name).getByRole('checkbox', { name: 'Select main' })).toBeInTheDocument();
    expect(name).toHaveAttribute('title', 'main');
    for (const cell of [owner, since, aheadBehind, pr]) {
      expect(cell).toHaveTextContent(NO_VALUE);
      expect(cell).not.toHaveAttribute('title');
    }
    expect(state).toHaveAttribute('title', NO_VALUE);
  });

  it('shows the commits ahead and behind', () => {
    const [cells] = renderRows([DRAFT], {
      ...SPEC,
      aheadBehind: (row) => row.worktree,
    });
    expect(cells[5]).toHaveTextContent('1 / 2');
    expect(cells[5]).toHaveAttribute('title', '1 ahead, 2 behind');
  });
});
