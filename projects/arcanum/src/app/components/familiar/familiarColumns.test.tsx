import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { familiarColumns, FamiliarRowActions } from './familiarColumns';

const { rows, unattached } = FIXTURE_FAMILIARS;
const actions = () => ({ onOpenTerminal: vi.fn(), onResume: vi.fn(), onRemove: vi.fn(), onPrune: vi.fn() });
const buttons = () => screen.queryAllByRole('button').map((b) => b.textContent);

describe('FamiliarRowActions', () => {
  it.each<{ kind: string; row: Familiar; want: string[] }>([
    { kind: 'a session in a worktree', row: rows[0], want: ['Terminal', 'Resume'] },
    { kind: 'a worktree without a session', row: rows[4], want: ['Terminal', 'Remove'] },
    { kind: 'an unattached session', row: unattached[0], want: ['Resume'] },
    { kind: 'a bare main checkout', row: { ...rows[4], worktree: { ...rows[4].worktree!, isMain: true } }, want: ['Terminal'] },
  ])('offers $want for $kind', ({ row, want }) => {
    render(<FamiliarRowActions row={row} actions={actions()} />);
    expect(buttons()).toEqual(want);
  });

  it.each([
    { row: rows[4], label: 'Terminal', callback: 'onOpenTerminal' as const },
    { row: rows[0], label: 'Resume', callback: 'onResume' as const },
    { row: rows[4], label: 'Remove', callback: 'onRemove' as const },
  ])('passes the row to $callback', ({ row, label, callback }) => {
    const spies = actions();
    render(<FamiliarRowActions row={row} actions={spies} />);
    fireEvent.click(screen.getByRole('button', { name: new RegExp(`^${label}:`) }));
    expect(spies[callback]).toHaveBeenCalledWith(row);
  });
});

describe('familiarColumns', () => {
  it('has the shared columns without ahead / behind', () => {
    expect(familiarColumns(actions()).map((c) => c.id)).toEqual(['glyph', 'name', 'owner', 'state', 'since', 'pr', 'actions']);
  });
});
