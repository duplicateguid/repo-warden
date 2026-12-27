/**
 * The Familiars table's columns, built on the shared worktree columns, so every
 * skin's presenter reads the same cells.
 */
import type { Familiar } from '../../api/client';
import type { DataColumn } from '../../skins/primitives/DataTable';
import type { FamiliarActions } from '../../views/useFamiliarActions';
import { worktreeColumns, type WorktreeColumnsSpec } from './columns';
import { OpenSessionButton, RowActionButton, TERMINAL_ACTION, type RowActionLook } from './RowActionButton';
import { familiarLocation, familiarName, familiarStateDetail } from './familiarRows';

interface RowAction extends RowActionLook {
  shown: (row: Familiar) => boolean;
  run: (actions: FamiliarActions, row: Familiar) => void;
}

const ROW_ACTIONS: ReadonlyArray<RowAction> = [
  {
    ...TERMINAL_ACTION,
    shown: (row) => Boolean(row.repoId && row.worktree),
    run: (actions, row) => actions.onOpenTerminal(row),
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
  const { session } = row;
  return (
    <>
      {ROW_ACTIONS.filter((action) => action.shown(row)).map(({ shown: _shown, run, ...look }) => (
        <RowActionButton key={look.label} {...look} target={familiarName(row)} onClick={() => run(actions, row)} />
      ))}
      {session && <OpenSessionButton session={session} target={familiarName(row)} onOpen={() => actions.onOpenSession(row)} />}
    </>
  );
}

/** What the grouping adds to the name cell; its `secondary` replaces the location. */
export type NameParts = Partial<
  Pick<WorktreeColumnsSpec<Familiar>['name'], 'secondary' | 'leading' | 'note' | 'after' | 'anchor' | 'wide'>
>;

export function familiarColumns(actions: FamiliarActions, parts: NameParts = {}): DataColumn<Familiar>[] {
  return worktreeColumns<Familiar>({
    state: (row) => row.state,
    name: { header: 'Familiar', primary: familiarName, secondary: familiarLocation, ...parts },
    owner: { header: 'Repository', value: (row) => row.repoName },
    stateDetail: familiarStateDetail,
    since: (row) => row.stateSince,
    pr: (row) => row.pr,
    actions: (row) => <FamiliarRowActions row={row} actions={actions} />,
  });
}
