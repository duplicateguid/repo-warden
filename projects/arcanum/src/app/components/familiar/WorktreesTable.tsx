/**
 * One repository's worktrees as a table on the shared worktree columns, most
 * urgent first. It holds no state of its own beyond "copied": the section that
 * renders it owns the list, the selection and the requests.
 */
import { useEffect, useRef, useState } from 'react';
import { Check, Copy } from 'lucide-react';
import type { Origin, RepoWorktree, Session, WorktreeInfo } from '../../api/client';
import { DataTable } from '../../skins/primitives/DataTable';
import { Surface } from '../../skins/primitives/Surface';
import { Checkbox } from '../Checkbox';
import { worktreeColumns } from './columns';
import { nothingToLoseDetail } from './familiarRows';
import { OpenSessionButton, RowActionButton, TERMINAL_ACTION, type RowActionLook } from './RowActionButton';
import { ORIGIN_LABELS, STATE_META } from './stateMeta';

/**
 * A worktree as the per-repo response gives it. The state, session and upstream
 * details are optional, so a list from a server that does not send them yet
 * still draws.
 */
export type WorktreeRow = WorktreeInfo & Partial<Omit<RepoWorktree, keyof WorktreeInfo>>;

export interface WorktreesTableProps {
  rows: ReadonlyArray<WorktreeRow>;
  isSelected: (row: WorktreeRow) => boolean;
  /** A row whose removal is in flight: its controls are disabled. */
  isPending: (row: WorktreeRow) => boolean;
  onToggleSelected: (row: WorktreeRow) => void;
  onOpenTerminal: (row: WorktreeRow) => void;
  onOpenSession: (row: WorktreeRow) => void;
  onRemove: (row: WorktreeRow) => void;
}

export const WORKTREES_LABEL = 'Worktrees';
const COPY_PATH = 'Copy path';
const COPIED_MS = 1500;
const DETAIL_SEPARATOR = ' · ';
/** Where Claude keeps the worktrees it makes, inside a repository. */
const CLAUDE_WORKTREES = '/.claude/worktrees/';

const STATUS_LABELS: Record<Exclude<WorktreeInfo['status'], ''>, string> = {
  clean: 'Clean',
  uncommitted: 'Uncommitted',
  ahead: 'Ahead',
  behind: 'Behind',
  diverged: 'Diverged',
  conflict: 'Conflict',
};

/** The branch, or else where a detached worktree stands. */
export function worktreeLabel(wt: Pick<WorktreeInfo, 'branch' | 'detached' | 'head'>): string {
  if (wt.branch) return wt.branch;
  if (wt.detached) return `detached @ ${wt.head}`;
  return wt.head || '(unknown)';
}

/** Who made the worktree: its session's origin, or else where it sits says. */
export function worktreeOrigin({ session, path }: Pick<WorktreeRow, 'session' | 'path'>): Origin {
  if (session) return session.origin;
  return path.includes(CLAUDE_WORKTREES) ? 'claude' : 'user';
}

function sessionLine(session: Session | undefined): string | undefined {
  if (!session) return undefined;
  return session.waitingFor ? `Waiting for ${session.waitingFor}` : session.name;
}

function statusLine({ status, uncommittedChanges }: WorktreeRow): string | undefined {
  if (!status) return undefined;
  const count = uncommittedChanges > 0 ? ` (${uncommittedChanges})` : '';
  return `${STATUS_LABELS[status]}${count}`;
}

/**
 * The line under the state: the session, then what git says of the worktree, or
 * that a parked one has nothing to lose.
 */
export function worktreeStateDetail(wt: WorktreeRow): string | undefined {
  if (wt.nothingToLose) return nothingToLoseDetail(wt.pr);
  const parts = [sessionLine(wt.session), wt.prunable && 'Missing', wt.merged && 'Merged', wt.locked && 'Locked', statusLine(wt)];
  return parts.filter(Boolean).join(DETAIL_SEPARATOR) || undefined;
}

/** Rank of a row's state; a row without one comes after every state. */
const urgency = ({ state }: WorktreeRow) => (state ? STATE_META[state].order : Number.MAX_SAFE_INTEGER);

/** Most urgent first; rows of one state keep the order they came in. */
export function sortByUrgency(rows: ReadonlyArray<WorktreeRow>): WorktreeRow[] {
  return [...rows].sort((a, b) => urgency(a) - urgency(b));
}

/** Whether Prune would take the worktree: landed or orphaned, without a live session. */
export function isPrunableWorktree({ state, session, isMain }: WorktreeRow): boolean {
  return !isMain && !session && (state === 'landed' || state === 'orphaned');
}

/**
 * Whether the worktree may be selected for removal: never the main checkout,
 * which is the repository itself, and never one with a live session.
 */
export function isSelectableWorktree({ isMain, session }: Pick<WorktreeRow, 'isMain' | 'session'>): boolean {
  return !isMain && !session;
}

function CopyPathButton({ path }: Readonly<{ path: string }>) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);

  const copy = () => {
    void navigator.clipboard.writeText(path);
    setCopied(true);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(false), COPIED_MS);
  };

  return (
    <button
      type="button"
      onClick={copy}
      title={COPY_PATH}
      aria-label={`${COPY_PATH}: ${path}`}
      className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)]"
    >
      {copied ? <Check className="h-3 w-3 text-[var(--arc-accent-green)]" /> : <Copy className="h-3 w-3" />}
    </button>
  );
}

interface RowAction extends RowActionLook {
  shown: (row: WorktreeRow) => boolean;
  run: (props: WorktreesTableProps, row: WorktreeRow) => void;
  /** Whether a removal in flight disables it. */
  destructive?: boolean;
}

const ROW_ACTIONS: ReadonlyArray<RowAction> = [
  { ...TERMINAL_ACTION, shown: () => true, run: (props, row) => props.onOpenTerminal(row) },
  {
    // Never a worktree with a live session, and never the main checkout.
    label: 'Remove',
    accent: 'red',
    shown: (row) => !row.isMain && !row.session,
    run: (props, row) => props.onRemove(row),
    destructive: true,
  },
];

function RowActions({ row, props }: Readonly<{ row: WorktreeRow; props: WorktreesTableProps }>) {
  const pending = props.isPending(row);
  return (
    <>
      <CopyPathButton path={row.path} />
      {ROW_ACTIONS.filter((action) => action.shown(row)).map(({ shown: _shown, run, destructive, ...look }) => (
        <RowActionButton
          key={look.label}
          {...look}
          target={worktreeLabel(row)}
          onClick={() => run(props, row)}
          disabled={destructive && pending}
        />
      ))}
      {row.session && (
        <OpenSessionButton session={row.session} target={worktreeLabel(row)} onOpen={() => props.onOpenSession(row)} />
      )}
    </>
  );
}

function SelectRow({ row, props }: Readonly<{ row: WorktreeRow; props: WorktreesTableProps }>) {
  // Nothing to tick where removal is not offered; the gap keeps the names aligned.
  if (!isSelectableWorktree(row)) return <span aria-hidden="true" className="h-4 w-4 shrink-0" />;
  return (
    <Checkbox
      checked={props.isSelected(row)}
      onChange={() => props.onToggleSelected(row)}
      disabled={props.isPending(row)}
      aria-label={`Select worktree ${worktreeLabel(row)}`}
    />
  );
}

const upstream = ({ ahead, behind }: WorktreeRow) =>
  typeof ahead === 'number' && typeof behind === 'number' ? { ahead, behind } : undefined;

function columnsFor(props: WorktreesTableProps) {
  return worktreeColumns<WorktreeRow>({
    // The repository page has a side rail, so less room than Familiars.
    compact: true,
    state: (row) => row.state,
    name: {
      header: 'Worktree',
      primary: (row) => (row.isMain ? `${worktreeLabel(row)} (main checkout)` : worktreeLabel(row)),
      secondary: (row) => row.path,
      aheadBehind: upstream,
      leading: (row) => <SelectRow row={row} props={props} />,
    },
    owner: { header: 'Made by', value: (row) => ORIGIN_LABELS[worktreeOrigin(row)] },
    stateDetail: worktreeStateDetail,
    since: (row) => row.stateSince,
    pr: (row) => row.pr,
    actions: (row) => <RowActions row={row} props={props} />,
  });
}

export function WorktreesTable(props: Readonly<WorktreesTableProps>) {
  return (
    // The surface only gives the table its inks on a paper skin: no ground, frame or padding of its own.
    <Surface as="div" className="border-0 bg-transparent p-0">
      <DataTable
        label={WORKTREES_LABEL}
        columns={columnsFor(props)}
        rows={sortByUrgency(props.rows)}
        rowKey={(row) => row.path}
        isSelected={props.isSelected}
      />
    </Surface>
  );
}
