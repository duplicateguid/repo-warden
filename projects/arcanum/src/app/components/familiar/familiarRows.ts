/**
 * How the Familiars rows are named, searched and grouped. Shared by the view and
 * by each skin's presenter.
 */
import { WORKTREE_STATES, type Familiar, type Origin, type PRRef } from '../../api/client';
import type { DataGroup } from '../../skins/primitives/DataTable';
import { NO_VALUE, ORIGIN_LABELS, STATE_META } from './stateMeta';

export const FAMILIAR_GROUPINGS = ['state', 'repo', 'origin', 'lineage'] as const;
export type FamiliarGroupBy = (typeof FAMILIAR_GROUPINGS)[number];
/** The groupings that sort rows into named buckets; lineage draws trees. */
export type BucketGroupBy = Exclude<FamiliarGroupBy, 'lineage'>;

export const UNATTACHED_GROUP = 'Unattached';
/** What the unattached group holds; the tooltip of its heading. */
export const UNATTACHED_HINT = 'Agent sessions whose directory is in no tracked repository';

export interface FamiliarGroup extends DataGroup<Familiar> {
  /** Set when the group is one repository's. */
  repoId?: string;
  /** That repository's name, without the id that tells same names apart. */
  repoName?: string;
}

const lastSegment = (path: string) => path.replace(/\/+$/, '').split('/').pop() || path;

/** The session's name, or else the worktree's branch or folder. */
export function familiarName({ session, worktree }: Familiar): string {
  if (session) return session.name || lastSegment(session.cwd);
  if (worktree) return worktree.branch || lastSegment(worktree.path);
  return NO_VALUE;
}

/** The line under the name: a session's branch or directory, else the path. */
export function familiarLocation({ session, worktree }: Familiar): string | undefined {
  if (session) return worktree?.branch || session.cwd;
  return worktree?.path;
}

const counted = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`;

/** The line under the state of a parked worktree a prune can take on request. */
export function nothingToLoseDetail(pr: PRRef | undefined): string {
  return pr?.state === 'OPEN' ? 'Nothing to lose · PR open' : 'Nothing to lose';
}

/** Why a worktree without a session is unfinished, when git says so. */
function unfinishedDetail({ state, worktree }: Familiar): string | undefined {
  const changes = worktree?.uncommittedChanges ?? 0;
  if (changes > 0) return counted(changes, 'uncommitted change');
  const ahead = worktree?.ahead ?? 0;
  if ((state === 'parked' || state === 'at-risk') && ahead > 0) return counted(ahead, 'unpushed commit');
  return undefined;
}

/** The line under the state: what is waited for, what removal would lose, or who made it. */
export function familiarStateDetail(row: Familiar): string {
  const { session, origin, pr } = row;
  if (session) return session.waitingFor ? `Waiting for ${session.waitingFor}` : ORIGIN_LABELS[origin];
  if (row.nothingToLose) return nothingToLoseDetail(pr);
  return unfinishedDetail(row) ?? ORIGIN_LABELS[origin];
}

/** Whether Prune would take the row: a landed or orphaned worktree without a live session. */
export function isPrunable({ state, session, worktree }: Familiar): boolean {
  return Boolean(worktree) && !session && (state === 'landed' || state === 'orphaned');
}

/** Whether a row matches the topbar search. */
export function matchesFamiliar(row: Familiar, query: string): boolean {
  const needle = query.trim().toLowerCase();
  const fields = [row.session?.name, row.session?.cwd, row.repoName, row.worktree?.branch, row.worktree?.path];
  return needle === '' || fields.some((field) => field?.toLowerCase().includes(needle));
}

function bucket(rows: ReadonlyArray<Familiar>, key: (row: Familiar) => string): Map<string, Familiar[]> {
  const groups = new Map<string, Familiar[]>();
  for (const row of rows) {
    const id = key(row);
    const group = groups.get(id);
    if (group) group.push(row);
    else groups.set(id, [row]);
  }
  return groups;
}

function byState(rows: ReadonlyArray<Familiar>): FamiliarGroup[] {
  const groups = bucket(rows, (row) => row.state);
  return WORKTREE_STATES.filter((state) => groups.has(state)).map((state) => ({
    name: STATE_META[state].label,
    rows: groups.get(state) ?? [],
  }));
}

function byOrigin(rows: ReadonlyArray<Familiar>): FamiliarGroup[] {
  const groups = bucket(rows, (row) => row.origin);
  return (Object.keys(ORIGIN_LABELS) as Origin[])
    .filter((origin) => groups.has(origin))
    .map((origin) => ({ name: ORIGIN_LABELS[origin], rows: groups.get(origin) ?? [] }));
}

/** Repositories in the order of their most urgent row; same names are told apart by id. */
function byRepo(rows: ReadonlyArray<Familiar>): FamiliarGroup[] {
  const seen = new Set<string>();
  return [...bucket(rows, (row) => row.repoId ?? '')].map(([repoId, grouped]) => {
    const label = grouped[0].repoName ?? NO_VALUE;
    const name = seen.has(label) ? `${label} (${repoId})` : label;
    seen.add(label);
    return { name, repoId, repoName: label, rows: grouped };
  });
}

const GROUPERS: Record<BucketGroupBy, (rows: ReadonlyArray<Familiar>) => FamiliarGroup[]> = {
  state: byState,
  repo: byRepo,
  origin: byOrigin,
};

/** The table's groups, with the unattached sessions always last. */
export function familiarGroups(
  rows: ReadonlyArray<Familiar>,
  unattached: ReadonlyArray<Familiar>,
  groupBy: BucketGroupBy,
): FamiliarGroup[] {
  const groups = GROUPERS[groupBy](rows);
  return unattached.length > 0 ? [...groups, { name: UNATTACHED_GROUP, title: UNATTACHED_HINT, rows: unattached }] : groups;
}
