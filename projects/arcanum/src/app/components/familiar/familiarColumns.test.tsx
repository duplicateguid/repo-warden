import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { familiarColumns, FamiliarRowActions } from './familiarColumns';

const { rows, unattached } = FIXTURE_FAMILIARS;
const actions = () => ({ onOpenTerminal: vi.fn(), onOpenSession: vi.fn(), onRemove: vi.fn(), onPrune: vi.fn() });
const controls = () => [...screen.queryAllByRole('button'), ...screen.queryAllByRole('link')].map((b) => b.getAttribute('aria-label')?.split(':')[0]);

describe('FamiliarRowActions', () => {
  it.each<{ kind: string; row: Familiar; want: string[] }>([
    { kind: 'a session in a worktree', row: rows[0], want: ['Open terminal', 'Open'] },
    { kind: 'a worktree without a session', row: rows[4], want: ['Open terminal', 'Remove'] },
    { kind: 'an unattached session', row: unattached[0], want: ['Open'] },
    { kind: 'a bare main checkout', row: { ...rows[4], worktree: { ...rows[4].worktree!, isMain: true } }, want: ['Open terminal'] },
  ])('offers $want for $kind', ({ row, want }) => {
    render(<FamiliarRowActions row={row} actions={actions()} />);
    expect(controls()).toEqual(want);
  });

  it.each([
    { row: rows[4], label: 'Open terminal', callback: 'onOpenTerminal' as const },
    { row: rows[1], label: 'Open', callback: 'onOpenSession' as const },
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
