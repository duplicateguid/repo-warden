/**
 * What a repository's page says of its worktrees: how many, in which states,
 * and links to the Familiars page, where they are managed. With the Familiars
 * aspect off it only counts them.
 */
import { useCallback, useEffect, useId, useState, type ReactNode } from 'react';
import { Link } from 'react-router';
import { GitMerge, Loader2 } from 'lucide-react';
import { toast } from 'sonner';
import { api, type Familiar, type RepoWorktree, type WorktreeInfo } from '../../api/client';
import { useLiveRefresh } from '../../hooks/useLiveRefresh';
import { toolbarToggle } from '../../lib/controls';
import { FAMILIAR_LIVE_EVENTS, WORKTREE_STATES, type WorktreeState } from '../../lib/familiar-constants';
import { codexAspectLink } from '../../views/codexTypes';
import type { FamiliarsState } from '../../views/useFamiliars';
import { FAMILIARS_ASPECT } from '../../shell/destinations';
import { cleanUpTargets, totalParked, totalStale } from './cleanUp';
import { COUNTED_GROUP, familiarsLink } from './familiarsLink';
import { FAMILIAR_TEXT } from './FamiliarTable';
import { StateGlyph } from './StateGlyph';
import { STATE_META } from './stateMeta';

const WORKTREES_LABEL = 'Worktrees';
const LOADING_TEXT = 'Loading worktrees…';
const WORKTREE_REFRESH_MS = 300;

export const SUMMARY_TEXT = {
  open: 'Open in Familiars',
  off: 'Familiars is off, so worktrees cannot be managed here.',
  codex: 'Turn it on in the Codex',
  noCleanUp: 'no worktrees can be cleaned up',
  states: 'Worktree states',
} as const;

export interface WorktreesSummaryProps {
  repoId: string;
  /** The repository list's worktrees, shown until this section has read its own. */
  initial?: ReadonlyArray<WorktreeInfo>;
  /** Null while the Familiars aspect is off, undefined while that is not known. */
  familiars?: FamiliarsState | null;
}

const counted = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`;

function Section({ total, action, children }: Readonly<{ total: number; action?: ReactNode; children: ReactNode }>) {
  return (
    <div className="border-t border-[var(--arc-border)] pt-4 mt-2 space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium flex items-center gap-1.5">
          <GitMerge className="w-3 h-3" /> {WORKTREES_LABEL}
          {total > 0 ? ` · ${total}` : ''}
        </span>
        {action}
      </div>
      {children}
    </div>
  );
}

const Loading = () => (
  <div className="flex items-center gap-2 text-xs text-[var(--arc-text-muted)] py-2">
    <Loader2 className="w-3.5 h-3.5 animate-spin" /> {LOADING_TEXT}
  </div>
);

const LINK = 'underline underline-offset-2 hover:text-[var(--arc-accent-cyan)]';

/** One state present, which opens Familiars on this repository's worktrees in it. */
function StateChip({ repoId, state, count }: Readonly<{ repoId: string; state: WorktreeState; count: number }>) {
  const { label } = STATE_META[state];
  return (
    <Link
      to={familiarsLink({ repo: repoId, state, group: COUNTED_GROUP })}
      aria-label={`${label}: ${count}`}
      className={`${toolbarToggle(false)} !h-7 !gap-1.5 !px-2.5 !text-[11px]`}
    >
      <span aria-hidden="true" className="flex">
        <StateGlyph state={state} />
      </span>
      {label} {count}
    </Link>
  );
}

/** What a clean-up could remove: the landed and orphaned worktrees or, with none, the spare parked ones. */
function CleanUpLine({ repoId, rows }: Readonly<{ repoId: string; rows: ReadonlyArray<Familiar> }>) {
  const targets = cleanUpTargets(rows);
  const stale = totalStale(targets);
  const parked = totalParked(targets);
  if (stale + parked === 0) return <>{SUMMARY_TEXT.noCleanUp}</>;
  return (
    <Link to={familiarsLink({ repo: repoId, group: COUNTED_GROUP })} className={LINK}>
      {stale > 0 ? counted(stale, 'worktree') : counted(parked, 'parked worktree')} can be cleaned up
    </Link>
  );
}

/** The paths of the linked worktrees among the rows, each once however many sessions it has. */
const linkedPaths = (rows: ReadonlyArray<Familiar>) =>
  new Set(rows.flatMap((row) => (row.worktree && !row.worktree.isMain ? [row.worktree.path] : [])));

function LiveSummary({ repoId, rows }: Readonly<{ repoId: string; rows: ReadonlyArray<Familiar> }>) {
  const sessions = rows.filter((row) => row.session).length;
  const linked = linkedPaths(rows).size;
  const rowCountId = useId();
  // The chips count rows, which the heading's worktrees are not when they differ.
  const showRowCount = rows.length !== linked;
  return (
    <Section
      total={linked}
      action={
        <Link to={familiarsLink({ repo: repoId })} className={`text-xs text-[var(--arc-text-secondary)] ${LINK}`}>
          {SUMMARY_TEXT.open}
        </Link>
      }
    >
      {showRowCount && (
        <p id={rowCountId} className="text-[11px] text-[var(--arc-text-muted)]">
          {counted(rows.length, 'row')} in Familiars
        </p>
      )}
      <div
        role="group"
        aria-label={SUMMARY_TEXT.states}
        aria-describedby={showRowCount ? rowCountId : undefined}
        className="flex flex-wrap gap-1"
      >
        {WORKTREE_STATES.map((state) => {
          const count = rows.filter((row) => row.state === state).length;
          return count > 0 && <StateChip key={state} repoId={repoId} state={state} count={count} />;
        })}
      </div>
      <p className="text-xs text-[var(--arc-text-secondary)]">
        {counted(sessions, 'live session')} · <CleanUpLine repoId={repoId} rows={rows} />
      </p>
    </Section>
  );
}

type PlainWorktree = WorktreeInfo & Partial<Pick<RepoWorktree, 'remoteGone'>>;

/** What git alone says of a worktree; each falls under the first that holds. */
const PLAIN_KINDS: ReadonlyArray<{ label: string; holds: (wt: PlainWorktree) => boolean }> = [
  { label: 'with uncommitted changes', holds: (wt) => wt.uncommittedChanges > 0 || wt.status === 'conflict' },
  { label: 'with no commits yet', holds: (wt) => Boolean(wt.fresh) },
  { label: 'merged', holds: (wt) => wt.merged },
  { label: 'branch gone', holds: (wt) => Boolean(wt.remoteGone) },
  { label: 'other', holds: () => true },
];

/** `N merged` and so on, for the kinds that are present. */
export function plainCounts(linked: ReadonlyArray<PlainWorktree>): string[] {
  const kinds = linked.map((wt) => PLAIN_KINDS.findIndex((kind) => kind.holds(wt)));
  return PLAIN_KINDS.flatMap(({ label }, kind) => {
    const count = kinds.filter((found) => found === kind).length;
    return count > 0 ? [`${count} ${label}`] : [];
  });
}

/** The counts without sessions, for when Familiars cannot say more; `notice` says why. */
function PlainSummary({ repoId, initial, notice }: Readonly<{ repoId: string; initial?: ReadonlyArray<WorktreeInfo>; notice: ReactNode }>) {
  const [worktrees, setWorktrees] = useState<ReadonlyArray<PlainWorktree>>(initial ?? []);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const response = await api.listWorktrees(repoId);
      setWorktrees(response.worktrees);
    } catch (e) {
      toast.error(`Failed to load worktrees: ${(e as Error).message}`);
    } finally {
      setLoading(false);
    }
  }, [repoId]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);
  useLiveRefresh(FAMILIAR_LIVE_EVENTS, () => void load(), { debounceMs: WORKTREE_REFRESH_MS, visibilityGated: true });

  const linked = worktrees.filter((wt) => !wt.isMain);
  if (!loading && linked.length === 0) return null;
  return (
    <Section total={linked.length}>
      {loading ? (
        <Loading />
      ) : (
        <>
          <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-[var(--arc-text-primary)]">
            {plainCounts(linked).map((count) => (
              <li key={count}>{count}</li>
            ))}
          </ul>
          <p className="text-xs text-[var(--arc-text-secondary)]">{notice}</p>
        </>
      )}
    </Section>
  );
}

const offNotice = (
  <>
    {SUMMARY_TEXT.off}{' '}
    <Link to={codexAspectLink(FAMILIARS_ASPECT)} className={LINK}>
      {SUMMARY_TEXT.codex}
    </Link>
    .
  </>
);

/** The summary with Familiars on, from the rows the page itself shows. */
function FamiliarsSummary({ repoId, initial, familiars }: Readonly<WorktreesSummaryProps & { familiars: FamiliarsState }>) {
  const { data, loading, error } = familiars;
  if (!data) {
    return (
      <Section total={0}>
        {loading ? <Loading /> : <p className="text-xs text-[var(--arc-accent-red)]">{error}</p>}
      </Section>
    );
  }
  // Without a session registry the Familiars page shows nothing to link to.
  if (!data.available) return <PlainSummary repoId={repoId} initial={initial} notice={FAMILIAR_TEXT.unavailable} />;
  const rows = data.rows.filter((row) => row.repoId === repoId);
  return rows.length > 0 ? <LiveSummary repoId={repoId} rows={rows} /> : null;
}

export function WorktreesSummary({ repoId, initial, familiars }: Readonly<WorktreesSummaryProps>) {
  if (familiars === undefined) return null;
  if (familiars === null) return <PlainSummary key={repoId} repoId={repoId} initial={initial} notice={offNotice} />;
  return <FamiliarsSummary repoId={repoId} initial={initial} familiars={familiars} />;
}
