/**
 * What the state filter offers, shared by each skin's presenter: every state
 * present, plus the chosen one even once it has emptied.
 */
import { WORKTREE_STATES, type WorktreeState } from '../../api/client';
import type { FamiliarStateFilterProps } from '../../views/useFamiliars';
import { STATE_META } from './stateMeta';

export const STATE_FILTER_LABEL = 'Filter by state';
const ALL_LABEL = 'All';

export interface StateFilterOption {
  /** Null for the option that shows every state. */
  state: WorktreeState | null;
  label: string;
  count: number;
  pressed: boolean;
  /** Chooses the option; choosing the chosen state again releases it. */
  choose: () => void;
}

export function stateFilterOptions({ rows, selected, onSelect }: Readonly<FamiliarStateFilterProps>): StateFilterOption[] {
  const count = (state: WorktreeState) => rows.filter((row) => row.state === state).length;
  const all: StateFilterOption = {
    state: null,
    label: ALL_LABEL,
    count: rows.length,
    pressed: selected === null,
    choose: () => onSelect(null),
  };
  const states = WORKTREE_STATES.filter((state) => count(state) > 0 || state === selected).map((state) => ({
    state,
    label: STATE_META[state].label,
    count: count(state),
    pressed: selected === state,
    choose: () => onSelect(selected === state ? null : state),
  }));
  return [all, ...states];
}
