/**
 * The details of the selected familiar, always shown beside or below the table: what it
 * is, what can be done with it, and what is known of its session, worktree,
 * pull request and clean-up. A section with nothing to show is left out.
 *
 * The pane's ground, border and shadow are the skin stylesheets'.
 */
import { Fragment, type ReactNode } from 'react';
import { Link } from 'react-router';
import { cn } from '@loom/utils';
import type { Familiar, Job, PRRef, WorktreeDetail } from '../../api/client';
import { openInEditor, type FamiliarActions } from '../../views/familiars/useFamiliarActions';
import { JobActions } from '../jobs/JobActions';
import { OpenInEditorButton } from '../OpenInEditorButton';
import { describePR, Line } from './columns';
import { familiarsLink } from './familiarsLink';
import { familiarName, familiarPath, isDesktopSession, isEndedSession, sessionPurpose, worktreeLabel } from './familiarRows';
import { OpenSessionButton, RowActionButton } from './RowActionButton';
import { formatInState, NO_VALUE, STATE_META } from './stateMeta';
import { LiveStateGlyph } from './StateGlyph';

export const DETAILS_LABEL = 'Familiar details';

export const NOT_AVAILABLE = {
  open: 'No agent session is in this worktree',
  terminal: 'The session is in no tracked repository',
  copy: 'No directory is known',
  removeLive: 'A live agent session is in this worktree',
  removeNone: 'There is no worktree to remove',
  removeMain: 'The main checkout is the repository itself',
} as const;

export const CLEAN_UP_SAYS = {
  removes: 'Clean up will remove it.',
  whenParked: 'Clean up removes it only when parked worktrees are included: it has nothing to lose.',
  kept: 'Kept',
} as const;

const CHECKS: Record<string, string> = { pass: 'Passing', fail: 'Failing', pending: 'Running' };
const REVIEWS: Record<string, string> = {
  APPROVED: 'Approved',
  CHANGES_REQUESTED: 'Changes requested',
  REVIEW_REQUIRED: 'Review required',
};

/** How long since a time, when there is one. */
function age(time: string | undefined, now: number): string | undefined {
  return time && Date.parse(time) > 0 ? formatInState(time, now) : undefined;
}

/** `3 h ago`; nothing for a time that is missing, unreadable or the server's zero time. */
function ago(time: string | undefined, now: number): string | undefined {
  const elapsed = age(time, now);
  return elapsed && `${elapsed} ago`;
}

/** What Clean up would do with the row's worktree, as the server answers it. */
export function cleanUpSentence({ cleanup, nothingToLose }: Familiar): string | undefined {
  if (!cleanup) return undefined;
  if (cleanup.wouldRemove) return CLEAN_UP_SAYS.removes;
  if (nothingToLose) return CLEAN_UP_SAYS.whenParked;
  return cleanup.keptReason ? `${CLEAN_UP_SAYS.kept}: ${cleanup.keptReason}.` : `${CLEAN_UP_SAYS.kept}.`;
}

/** Why the row's worktree cannot be removed, or nothing when it can. */
export function removeBlocker({ session, repoId, worktree }: Familiar): string | undefined {
  if (session) return NOT_AVAILABLE.removeLive;
  if (!repoId || !worktree) return NOT_AVAILABLE.removeNone;
  return worktree.isMain ? NOT_AVAILABLE.removeMain : undefined;
}

/** `4 ahead, 2 behind`, or why there is nothing to count against. */
export function upstreamText({ hasUpstream, remoteGone, ahead, behind }: WorktreeDetail): string {
  if (remoteGone) return 'Upstream branch deleted';
  if (!hasUpstream) return 'No upstream';
  return ahead === 0 && behind === 0 ? 'Up to date' : `${ahead} ahead, ${behind} behind`;
}

function Actions({ row, actions }: Readonly<{ row: Familiar; actions: FamiliarActions }>) {
  const { session, repoId, worktree, job } = row;
  const target = familiarName(row);
  const noWorktree = repoId && worktree ? undefined : NOT_AVAILABLE.terminal;
  const noCopy = familiarPath(row) ? undefined : NOT_AVAILABLE.copy;
  const noRemove = removeBlocker(row);
  return (
    // Open takes a line and the others go two by two, so that no button is left
    // alone on a line in the narrow pane.
    <div role="group" aria-label="Actions" className="mt-3 grid grid-cols-2 gap-1.5">
      {!job && (
        <div className="col-span-2 grid">
          {session ? (
            <OpenSessionButton session={session} target={target} onOpen={() => actions.onOpenSession(row)} />
          ) : (
            <RowActionButton label="Open" accent="purple" target={target} reason={NOT_AVAILABLE.open} disabled onClick={() => actions.onOpen(row)} />
          )}
        </div>
      )}
      {/* The terminal of a job's session is opened by the buttons of the job. */}
      <RowActionButton label={job ? 'New terminal' : 'Open terminal'} accent="cyan" target={target} reason={noWorktree} disabled={Boolean(noWorktree)} onClick={() => actions.onOpenTerminal(row)} />
      <OpenInEditorButton open={() => openInEditor(repoId ?? '', worktree)} target={target} unavailable={noWorktree} />
      <RowActionButton label="Copy path" accent="blue" target={target} reason={noCopy} disabled={Boolean(noCopy)} onClick={() => actions.onCopyPath(row)} />
      <RowActionButton label="Remove" accent="red" target={target} reason={noRemove} disabled={Boolean(noRemove)} onClick={() => actions.onRemove(row)} />
    </div>
  );
}

function Section({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className="mt-3 border-t border-[var(--arc-border)] pt-2">
      <h3 className="mb-1 text-[11px] font-semibold uppercase tracking-[0.06em] text-[var(--arc-text-muted)]">{title}</h3>
      {children}
    </section>
  );
}

/** A label and what it says; an entry that says nothing is left out. */
type Entry = readonly [label: string, value: ReactNode];

/** A section of labelled values, left out when none of them says anything. */
function Facts({ title, entries }: Readonly<{ title: string; entries: ReadonlyArray<Entry> }>) {
  const shown = entries.filter(([, value]) => Boolean(value));
  if (shown.length === 0) return null;
  return (
    <Section title={title}>
      <dl className="grid grid-cols-[max-content_minmax(0,1fr)] gap-x-3 gap-y-1">
        {shown.map(([label, value]) => (
          <Fragment key={label}>
            <dt className="text-[var(--arc-text-muted)]">{label}</dt>
            <dd className="min-w-0 break-words">{value}</dd>
          </Fragment>
        ))}
      </dl>
    </Section>
  );
}

/** Who started the row's session or subagent worktree. */
export interface StartedBy {
  name: string;
  /** Goes to that row; left out when it is not shown. */
  onShow?: () => void;
}

function parentLink(startedBy: StartedBy | undefined): ReactNode {
  if (!startedBy) return undefined;
  const { name, onShow } = startedBy;
  if (!onShow) return name;
  return (
    <button type="button" onClick={onShow} className="text-left text-xs font-normal text-[var(--arc-accent-cyan)] underline underline-offset-2">
      {name}
    </button>
  );
}

/** The job of a session that Arcanum started: what it is for, and its buttons. */
function JobSection({ job }: Readonly<{ job: Job }>) {
  const purpose = sessionPurpose(job);
  return (
    <Section title="Job">
      <p className="mb-2">
        {purpose ? `Started by Arcanum for “${purpose}”.` : 'Started by Arcanum.'}{' '}
        <Link to={familiarsLink({ tab: 'jobs', job: job.id })} className="text-[var(--arc-accent-cyan)] underline underline-offset-2">
          Show in Jobs
        </Link>
      </p>
      <JobActions key={job.id} job={job} />
    </Section>
  );
}

function sessionFacts({ session }: Familiar, startedBy: StartedBy | undefined, now: number): Entry[] {
  if (!session) return [];
  const { waitingFor, statusSince, startedAt } = session;
  const waited = age(statusSince, now);
  return [
    ['Runs in', isDesktopSession(session) ? 'Claude desktop app' : 'A terminal'],
    ['Waiting for', waitingFor && [waitingFor, waited && `for ${waited}`].filter(Boolean).join(', ')],
    ['Started by', parentLink(startedBy)],
    ['Started', ago(startedAt, now)],
  ];
}

function lastCommit({ lastCommit: commit }: WorktreeDetail, now: number): string | undefined {
  if (!commit) return undefined;
  return [commit.subject, ago(commit.at, now)].filter(Boolean).join(', ');
}

function worktreeFacts({ worktree }: Familiar, now: number): Entry[] {
  if (!worktree) return [];
  const { path, isMain, uncommittedChanges } = worktree;
  const branch = worktreeLabel(worktree);
  return [
    ['Branch', isMain ? `${branch} (main checkout)` : branch],
    ['Path', <span key="path" title={path}><Line text={path} keepEnd className="" /></span>],
    ['Upstream', upstreamText(worktree)],
    ['Uncommitted', uncommittedChanges > 0 ? `${uncommittedChanges} ${uncommittedChanges === 1 ? 'file' : 'files'}` : 'Nothing'],
    ['Last commit', lastCommit(worktree, now)],
  ];
}

/** `merged` or `draft`; nothing for an open pull request that is ready. */
function prStanding({ state, isDraft }: PRRef): string | undefined {
  if (state !== 'OPEN') return state.toLowerCase();
  return isDraft ? 'draft' : undefined;
}

function pullRequestFacts({ pr }: Familiar): Entry[] {
  if (!pr) return [];
  const standing = prStanding(pr);
  return [
    [
      'Number',
      <span key="number">
        <a href={pr.url} target="_blank" rel="noopener noreferrer" aria-label={describePR(pr)} className="hover:underline">
          #{pr.number}
        </a>
        {standing && ` (${standing})`}
      </span>,
    ],
    ['Title', pr.title],
    ['Checks', pr.checks && (CHECKS[pr.checks] ?? pr.checks)],
    ['Review', pr.review && (REVIEWS[pr.review] ?? pr.review)],
  ];
}

function Heading({ row, now }: Readonly<{ row: Familiar; now: number }>) {
  const { state, stateSince, repoName } = row;
  const inState = stateSince && Date.parse(stateSince) > 0 ? formatInState(stateSince, now) : NO_VALUE;
  return (
    <header>
      <h2 className="text-sm font-semibold leading-5 break-words">{familiarName(row)}</h2>
      <p className="mt-1 flex items-center gap-2">
        {/* The words beside it name the state. */}
        <span aria-hidden="true" className="flex">
          <LiveStateGlyph state={state} />
        </span>
        <span>
          {isEndedSession(row) ? 'Ended' : STATE_META[state].label}
          {inState !== NO_VALUE && (isEndedSession(row) ? ` ${inState} ago` : ` for ${inState}`)}
        </span>
      </p>
      {row.job && !row.session && <p className="break-words text-[var(--arc-text-muted)]">In the repository's own checkout</p>}
      {repoName && <p className="break-words text-[var(--arc-text-muted)]">{repoName}</p>}
    </header>
  );
}

export interface FamiliarDetailsProps {
  row: Familiar;
  actions: FamiliarActions;
  startedBy?: StartedBy;
  className?: string;
  /** The clock of the ages; defaults to `Date.now`. */
  now?: () => number;
}

export function FamiliarDetails({ row, actions, startedBy, className, now = Date.now }: Readonly<FamiliarDetailsProps>) {
  const time = now();
  const clean = cleanUpSentence(row);
  return (
    <aside aria-label={DETAILS_LABEL} className={cn('arc-surface arc-familiar-pane text-xs', className)}>
      <Heading row={row} now={time} />
      {row.job && <JobSection job={row.job} />}
      {(!row.job || row.session) && <Actions row={row} actions={actions} />}
      <Facts title="Session" entries={sessionFacts(row, startedBy, time)} />
      <Facts title="Worktree" entries={worktreeFacts(row, time)} />
      <Facts title="Pull request" entries={pullRequestFacts(row)} />
      {clean && (
        <Section title="Clean-up">
          <p className="break-words">{clean}</p>
        </Section>
      )}
    </aside>
  );
}
