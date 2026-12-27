import { fireEvent, render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { WorktreeState } from '../../api/client';
import { FamiliarStateFilter as LedgerStateFilter } from '../ledger/FamiliarStateFilter';
import { FIXTURE_FAMILIARS } from '../fixtureFamiliars';
import { FamiliarStateFilter } from './FamiliarStateFilter';

const rows = FIXTURE_FAMILIARS.rows.slice(0, 3);

describe.each([
  { skin: 'Tarot', Filter: FamiliarStateFilter },
  { skin: 'Ledger', Filter: LedgerStateFilter },
])('$skin FamiliarStateFilter', ({ Filter }) => {
  const show = (selected: WorktreeState | null = null) => {
    const onSelect = vi.fn();
    render(<Filter rows={rows} selected={selected} onSelect={onSelect} />);
    const buttons = within(screen.getByRole('group', { name: 'Filter by state' })).getAllByRole('button');
    return { onSelect, buttons };
  };
  const names = (buttons: HTMLElement[]) => buttons.map((button) => button.getAttribute('aria-label') ?? button.textContent);

  it('offers All and each state present, with its count', () => {
    const { buttons } = show();
    expect(names(buttons)).toEqual(['All 3', 'Needs you 1', 'Active 1', 'Resting 1']);
    expect(buttons.map((button) => button.getAttribute('aria-pressed'))).toEqual(['true', 'false', 'false', 'false']);
  });

  it('keeps the chosen state once it has emptied', () => {
    expect(names(show('landed').buttons)).toEqual(['All 3', 'Needs you 1', 'Active 1', 'Resting 1', 'Landed 0']);
  });

  it.each([
    { selected: null, press: 'Active 1', want: 'active' },
    { selected: 'active' as WorktreeState, press: 'Active 1', want: null },
    { selected: 'active' as WorktreeState, press: 'All 3', want: null },
  ])('choosing $press with $selected chosen selects $want', ({ selected, press, want }) => {
    const { onSelect } = show(selected);
    fireEvent.click(screen.getByRole('button', { name: press }));
    expect(onSelect).toHaveBeenCalledWith(want);
  });
});

describe('Tarot state cards', () => {
  it('rims the chosen card and draws the state in its window', () => {
    render(<FamiliarStateFilter rows={rows} selected="active" onSelect={vi.fn()} />);
    const chosen = screen.getByRole('button', { name: 'Active 1' });
    expect(chosen).toHaveClass('arc-paper', 'arc-paper-card');
    expect(chosen).toHaveAttribute('data-pinned', 'true');
    expect(screen.getByRole('button', { name: 'All 3' })).not.toHaveAttribute('data-pinned');
    expect(chosen.querySelector('.arc-arch [data-state="active"]')).not.toBeNull();
    expect(chosen.querySelector('.arc-state-count')).toHaveTextContent('1');
  });
});
