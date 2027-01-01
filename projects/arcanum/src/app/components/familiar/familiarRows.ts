/**
 * How the Familiars rows are named, searched and grouped. Shared by the view and
 * by each skin's presenter.
 */
import {
  WORKTREE_STATES,
  type Familiar,
  type InstructionAgentSessionKind,
  type Job,
  type Origin,
  type PRRef,
  type Session,
  type SessionStatus,
  type WorktreeInfo,
} from '../../api/client';
import type { DataGroup } from '../../skins/primitives/DataTable';
import { AGENT_SESSION_LABELS } from '../instructions/agentSession';
import { isUnfinished } from '../jobs/jobModel';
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

/** What a session of Arcanum was started for, in the words of the button that did. */
export const sessionPurpose = ({ session }: Job): string | undefined =>
  session && AGENT_SESSION_LABELS[session.kind as InstructionAgentSessionKind];

/** Whether the row is an agent session of Arcanum that has ended. */
export const isEndedSession = ({ job }: Familiar) => job !== undefined && !isUnfinished(job);

/** The session's name, or else the worktree's branch or folder, or what its job is called. */
export function familiarName({ session, worktree, job }: Familiar): string {
  if (session) return session.name || lastSegment(session.cwd);
  if (worktree) return worktree.branch || lastSegment(worktree.path);
  return job?.label ?? NO_VALUE;
}

/** The line under the name: a session's branch or directory, else the path, or what the session was for. */
export function familiarLocation({ session, worktree, job }: Familiar): string | undefined {
  if (session) return worktree?.branch || session.cwd;
  return worktree?.path ?? (job && sessionPurpose(job));
}

/** The branch, or else where a detached worktree stands. */
export function worktreeLabel(wt: Pick<WorktreeInfo, 'branch' | 'detached' | 'head'>): string {
  if (wt.branch) return wt.branch;
  if (wt.detached) return `detached @ ${wt.head}`;
  return wt.head || '(unknown)';
}

const counted = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`;

/** What is said of a parked worktree a prune can take on request. */
export function nothingToLoseDetail(pr: PRRef | undefined): string {
  return pr?.state === 'OPEN' ? 'Nothing to lose · PR open' : 'Nothing to lose';
}

const SESSION_REASONS: Record<SessionStatus, string> = {
  waiting: 'Waiting for you',
  busy: 'The session is working',
  idle: 'The session is idle',
};

/** Why a worktree without a session is in its state, from what git says of it. */
function worktreeReason({ state, worktree, nothingToLose, pr }: Familiar): string {
  if (!worktree) return NO_VALUE;
  const { prunable, uncommittedChanges, status, fresh, ahead, hasUpstream } = worktree;
  if (prunable) return 'Its directory is gone or no longer a worktree';
  if (uncommittedChanges > 0) return counted(uncommittedChanges, 'uncommitted change');
  if (status === 'conflict') return 'It has conflicts';
  if (fresh) return 'No commits yet';
  if (state === 'landed') return 'Already in the default branch';
  if (state === 'orphaned') return 'Its remote branch was deleted';
  if (nothingToLose) return nothingToLoseDetail(pr);
  if (ahead > 0) return counted(ahead, 'unpushed commit');
  return hasUpstream ? 'Not merged yet' : 'Its branch has no upstream';
}

/** The reason sentence: what is waited for, or why the worktree is in its state. */
export function familiarReason(row: Familiar): string {
  const { session, job } = row;
  if (!session && job) return isEndedSession(row) ? 'The session has ended' : 'The session is running';
  if (!session) return worktreeReason(row);
  return session.waitingFor ? `Waiting for ${session.waitingFor}` : SESSION_REASONS[session.status];
}

/** The directory the row is about: the worktree's, or else the session's. */
export function familiarPath({ session, worktree }: Familiar): string | undefined {
  return worktree?.path ?? session?.cwd;
}

/** Whether the desktop app runs the session, rather than a terminal. */
export function isDesktopSession({ origin, hostSessionId }: Pick<Session, 'origin' | 'hostSessionId'>): boolean {
  return Boolean(hostSessionId) || origin === 'claude-desktop';
}

/**
 * Whether Clean up takes the row's worktree without parked ones, as the server
 * answers it: the decision of the prune itself, so what keeps a worktree (a
 * lock, another worktree inside it) is not counted.
 */
export function isPrunable({ session, cleanup }: Familiar): boolean {
  return !session && cleanup?.wouldRemove === true;
}

/** When the row entered its state; a row without a time counts as the newest. */
function enteredAt({ stateSince }: Familiar): number {
  const at = Date.parse(stateSince ?? '');
  return Number.isNaN(at) ? Number.MAX_SAFE_INTEGER : at;
}

/** The most urgent first: by state, then the longest in it. */
export const byUrgency = (a: Familiar, b: Familiar) => STATE_META[a.state].order - STATE_META[b.state].order || enteredAt(a) - enteredAt(b);

/** The most urgent row: by state, then the longest in it. */
export function mostUrgentRow(rows: ReadonlyArray<Familiar>): Familiar | undefined {
  return rows.reduce<Familiar | undefined>((best, row) => (best && byUrgency(best, row) <= 0 ? best : row), undefined);
}

/** Whether a row matches the topbar search. */
export function matchesFamiliar(row: Familiar, query: string): boolean {
  const needle = query.trim().toLowerCase();
  const fields = [row.session?.name, row.session?.cwd, row.repoName, row.worktree?.branch, row.worktree?.path, row.job?.label, row.job && sessionPurpose(row.job)];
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
