/**
 * The Familiars table's columns, built on the shared worktree columns, so every
 * skin's presenter reads the same cells. The state is told by the glyph alone;
 * its words and the row's actions are in the details pane.
 */
import { Monitor, SquareTerminal } from 'lucide-react';
import type { Familiar } from '../../api/client';
import type { DataColumn } from '../../skins/primitives/DataTable';
import { accentBadge, ACCENT_BORDER } from '../../lib/controls';
import { glyphColumn, inStateColumn, nameColumn, ownerColumn, prColumn, type ColumnsSpec } from './columns';
import { removeBlocker } from './FamiliarDetails';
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

/** Marks a session that Arcanum runs in a job. */
export function JobMark({ job }: Readonly<Pick<Familiar, 'job'>>) {
  if (!job) return null;
  return (
    <span title="Started by Arcanum, in a job" className={`shrink-0 self-center rounded-full border px-1.5 text-[10.5px] font-normal leading-4 ${ACCENT_BORDER.purple} ${accentBadge('purple')}`}>
      job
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
export type NameParts = Partial<Pick<ColumnsSpec<Familiar>['name'], 'secondary' | 'leading' | 'note' | 'after'>>;

/*
 * A wide page has "Why" and a broader pane, which in a 1440px window leaves the
 * table little room. So "Why" and Repository are capped by the width of the
 * scrolling page (`cqw`), and Familiar asks for a little less.
 */
const WHY_WIDTH = 'w-[min(16rem,19cqw)]';
const OWNER_CAP = { wide: 'max-w-[clamp(6rem,calc(100cqw-1070px),12rem)]', narrow: 'max-w-[7rem]' } as const;
const NAME_MIN = { wide: 'min-w-[11rem]', narrow: 'min-w-[12rem]' } as const;

/** The reason sentence, in the room a wide page has for it: two lines, as every row is that tall. */
const WHY_COLUMN: DataColumn<Familiar> = {
  id: 'why',
  header: 'Why',
  title: familiarReason,
  cell: (row) => <span className={`line-clamp-2 whitespace-normal ${WHY_WIDTH}`}>{familiarReason(row)}</span>,
};

function spec(wide: boolean, parts: NameParts): ColumnsSpec<Familiar> {
  const size = wide ? 'wide' : 'narrow';
  return {
    animate: true,
    state: (row) => row.state,
    name: {
      header: 'Familiar',
      primary: familiarName,
      secondary: familiarLocation,
      aheadBehind: (row) => row.worktree,
      marks: (row) => ({
        before: (
          <>
            <JobMark job={row.job} />
            <SessionMark session={row.session} />
          </>
        ),
        after: <Uncommitted count={row.worktree?.uncommittedChanges ?? 0} />,
      }),
      minWidth: NAME_MIN[size],
      ...parts,
    },
    owner: { header: 'Repository', value: (row) => row.repoName, maxWidth: OWNER_CAP[size] },
    since: (row) => row.stateSince,
    pr: (row) => row.pr,
  };
}

export const UNSELECTABLE_PREFIX = 'Cannot be selected with others';

/** The name column, whose tooltip also says why a row takes no mark. */
function markableNameColumn(shared: ColumnsSpec<Familiar>): DataColumn<Familiar> {
  const name = nameColumn(shared);
  return {
    ...name,
    title: (row) => {
      const blocker = removeBlocker(row);
      return [name.title?.(row), blocker && `${UNSELECTABLE_PREFIX}: ${blocker}`].filter(Boolean).join('\n');
    },
  };
}

/** Glyph, Familiar, Repository, Why (on a wide page), In state and PR. */
export function familiarColumns(wide: boolean, parts: NameParts = {}): DataColumn<Familiar>[] {
  const shared = spec(wide, parts);
  return [
    glyphColumn(shared),
    markableNameColumn(shared),
    ownerColumn(shared),
    ...(wide ? [WHY_COLUMN] : []),
    inStateColumn(shared),
    prColumn(shared),
  ];
}
