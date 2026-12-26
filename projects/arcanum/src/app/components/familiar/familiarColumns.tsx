/**
 * The Familiars table's columns, built on the shared worktree columns, so every
 * skin's presenter reads the same cells.
 */
import type { Familiar } from '../../api/client';
import type { DataColumn } from '../../skins/primitives/DataTable';
import { accentAction, type AccentName } from '../../lib/controls';
import type { FamiliarActions } from '../../views/useFamiliarActions';
import { worktreeColumns } from './columns';
import { familiarLocation, familiarName, familiarStateDetail } from './familiarRows';

interface RowAction {
  label: string;
  accent: AccentName;
  shown: (row: Familiar) => boolean;
  run: (actions: FamiliarActions, row: Familiar) => void;
}

const ROW_ACTIONS: ReadonlyArray<RowAction> = [
  {
    label: 'Terminal',
    accent: 'cyan',
    shown: (row) => Boolean(row.repoId && row.worktree),
    run: (actions, row) => actions.onOpenTerminal(row),
  },
  {
    label: 'Resume',
    accent: 'purple',
    shown: (row) => Boolean(row.session),
    run: (actions, row) => actions.onResume(row),
  },
  {
    // Never a worktree with a live session, and never the main checkout.
    label: 'Remove',
    accent: 'red',
    shown: (row) => Boolean(row.repoId && row.worktree && !row.worktree.isMain && !row.session),
    run: (actions, row) => actions.onRemove(row),
  },
];

export function FamiliarRowActions({ row, actions }: Readonly<{ row: Familiar; actions: FamiliarActions }>) {
  return (
    <>
      {ROW_ACTIONS.filter((action) => action.shown(row)).map(({ label, accent, run }) => (
        <button
          key={label}
          type="button"
          onClick={() => run(actions, row)}
          aria-label={`${label}: ${familiarName(row)}`}
          className={accentAction(accent, 'sm')}
        >
          {label}
        </button>
      ))}
    </>
  );
}

export function familiarColumns(actions: FamiliarActions): DataColumn<Familiar>[] {
  return worktreeColumns<Familiar>({
    state: (row) => row.state,
    name: { header: 'Familiar', primary: familiarName, secondary: familiarLocation },
    owner: { header: 'Repository', value: (row) => row.repoName },
    stateDetail: familiarStateDetail,
    since: (row) => row.stateSince,
    pr: (row) => row.pr,
    actions: (row) => <FamiliarRowActions row={row} actions={actions} />,
  });
}
