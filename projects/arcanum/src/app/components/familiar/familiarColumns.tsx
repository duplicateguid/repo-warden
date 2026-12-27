/**
 * The Familiars table's columns, built on the shared worktree columns, so every
 * skin's presenter reads the same cells. The state is told by the glyph alone;
 * its words and the row's actions are in the details pane.
 */
import { Monitor, SquareTerminal } from 'lucide-react';
import type { Familiar } from '../../api/client';
import type { DataColumn } from '../../skins/primitives/DataTable';
import { glyphColumn, inStateColumn, nameColumn, ownerColumn, prColumn, type SharedColumnsSpec, type WorktreeColumnsSpec } from './columns';
import { familiarLocation, familiarName, familiarReason, isDesktopSession } from './familiarRows';

export const SESSION_KIND = { desktop: 'Desktop app session', terminal: 'Terminal session' } as const;

/** Whether the row's session is the desktop app's or a terminal's; nothing without one. */
function SessionMark({ session }: Readonly<Pick<Familiar, 'session'>>) {
  if (!session) return null;
  const desktop = isDesktopSession(session);
  const Icon = desktop ? Monitor : SquareTerminal;
  const label = desktop ? SESSION_KIND.desktop : SESSION_KIND.terminal;
  return (
    <span role="img" aria-label={label} title={label} className="flex shrink-0 self-center text-[var(--arc-text-muted)]">
      <Icon aria-hidden="true" className="h-3 w-3" />
    </span>
  );
}

/** A red `±N` for uncommitted files. */
function Uncommitted({ count }: Readonly<{ count: number }>) {
  if (count <= 0) return null;
  const words = `${count} uncommitted ${count === 1 ? 'file' : 'files'}`;
  return (
    <span role="img" aria-label={words} title={words} className="arc-wt-dirty shrink-0 whitespace-nowrap text-[11.5px] font-semibold tabular-nums">
      ±{count}
    </span>
  );
}

/** What the grouping adds to the name cell; its `secondary` replaces the location. */
export type NameParts = Partial<Pick<WorktreeColumnsSpec<Familiar>['name'], 'secondary' | 'leading' | 'note' | 'after'>>;

/** The reason sentence, in the room a wide page has for it. */
const WHY_COLUMN: DataColumn<Familiar> = {
  id: 'why',
  header: 'Why',
  title: familiarReason,
  cell: (row) => <span className="block max-w-[16rem] truncate">{familiarReason(row)}</span>,
};

function spec(wide: boolean, parts: NameParts): SharedColumnsSpec<Familiar> {
  return {
    animate: true,
    state: (row) => row.state,
    name: {
      header: 'Familiar',
      primary: familiarName,
      secondary: familiarLocation,
      aheadBehind: (row) => row.worktree,
      marks: (row) => ({
        before: <SessionMark session={row.session} />,
        after: <Uncommitted count={row.worktree?.uncommittedChanges ?? 0} />,
      }),
      minWidth: 'min-w-[12rem]',
      ...parts,
    },
    // Narrower without "Why", so that a long name never pushes the table sideways beside the pane.
    owner: { header: 'Repository', value: (row) => row.repoName, maxWidth: wide ? 'max-w-[12rem]' : 'max-w-[7rem]' },
    since: (row) => row.stateSince,
    pr: (row) => row.pr,
  };
}

/** Glyph, Familiar, Repository, Why (on a wide page), In state and PR. */
export function familiarColumns(wide: boolean, parts: NameParts = {}): DataColumn<Familiar>[] {
  const shared = spec(wide, parts);
  return [
    glyphColumn(shared),
    nameColumn(shared),
    ownerColumn(shared),
    ...(wide ? [WHY_COLUMN] : []),
    inStateColumn(shared),
    prColumn(shared),
  ];
}
