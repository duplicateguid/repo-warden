import { useState, type ReactNode } from 'react';
import { toast } from 'sonner';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@loom/ui/alert-dialog';
import type { Familiar } from '../../api/client';
import { toolbarToggle } from '../../lib/controls';
import { PRUNE_IGNORED_FILES } from '../../lib/familiar-constants';
import { Checkbox } from '../Checkbox';
import {
  chosenTargets,
  cleanUpSummary,
  cleanUpTargets,
  runCleanUp,
  totalParked,
  totalStale,
  type CleanUpResult,
  type CleanUpTarget,
} from './cleanUp';

const LABEL = 'Clean up';
const CONFIRM_TITLE = 'Clean up worktrees';
const CANCEL_CLASS =
  'bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] border-[var(--arc-border)] hover:bg-[var(--arc-border)] hover:text-[var(--arc-text-primary)]';
const ACTION_CLASS = 'bg-[var(--arc-accent-blue)] text-[var(--arc-bg-deep)] hover:bg-[var(--arc-accent-blue)]/90';

const noun = (count: number) => (count === 1 ? 'worktree' : 'worktrees');
const worktrees = (count: number) => `${count} ${noun(count)}`;
const spareParked = (count: number) => `${count} parked ${noun(count)} with nothing to lose (clean, with nothing unpushed)`;

/** What the confirmation asks; without stale worktrees it is about parked ones only. */
const question = (parkedOnly: boolean) =>
  `Remove the ${parkedOnly ? 'parked' : 'landed and orphaned'} worktrees of these repositories? Worktrees with a live session are kept. ${PRUNE_IGNORED_FILES}`;

function Shell({ open, onClose, title, description, children, footer }: Readonly<{
  open: boolean;
  onClose: () => void;
  title: string;
  description: string;
  children: ReactNode;
  footer: ReactNode;
}>) {
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && onClose()}>
      <AlertDialogContent className="bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] shadow-2xl">
        <AlertDialogHeader>
          <AlertDialogTitle className="text-base font-semibold text-[var(--arc-text-primary)]">{title}</AlertDialogTitle>
          <AlertDialogDescription className="text-sm text-[var(--arc-text-secondary)]">{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <div className="max-h-[40vh] overflow-y-auto text-sm text-[var(--arc-text-primary)]">{children}</div>
        <AlertDialogFooter>{footer}</AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function countOf({ stale, parked }: CleanUpTarget, includeParked: boolean): string {
  if (!includeParked || parked === 0) return worktrees(stale);
  if (stale === 0) return `${parked} parked`;
  return `${worktrees(stale)} and ${parked} parked`;
}

/** The tick that adds spare parked worktrees to a run, or, when they are all of it, the words it carries. */
function ParkedChoice({ count, parkedOnly, ticked, onTick }: Readonly<{
  count: number;
  parkedOnly: boolean;
  ticked: boolean;
  onTick: (ticked: boolean) => void;
}>) {
  if (count === 0) return null;
  if (parkedOnly) return <p className="mt-3">Remove {spareParked(count)}</p>;
  return (
    <label className="mt-3 flex cursor-pointer items-start gap-2">
      <Checkbox className="mt-0.5" checked={ticked} onChange={(e) => onTick(e.target.checked)} />
      <span>Also remove {spareParked(count)}</span>
    </label>
  );
}

function ConfirmCleanUp({ targets, onCancel, onConfirm }: Readonly<{
  targets: ReadonlyArray<CleanUpTarget>;
  onCancel: () => void;
  onConfirm: (includeParked: boolean) => void;
}>) {
  const [ticked, setTicked] = useState(false);
  const parked = totalParked(targets);
  // With nothing stale, confirming is the choice to remove the parked ones.
  const parkedOnly = totalStale(targets) === 0;
  const includeParked = parkedOnly || ticked;
  return (
    <Shell
      open
      onClose={onCancel}
      title={CONFIRM_TITLE}
      description={question(parkedOnly)}
      footer={
        <>
          <AlertDialogCancel className={CANCEL_CLASS}>Cancel</AlertDialogCancel>
          <AlertDialogAction className={ACTION_CLASS} onClick={() => onConfirm(includeParked)}>
            {LABEL}
          </AlertDialogAction>
        </>
      }
    >
      <ul>
        {chosenTargets(targets, includeParked).map((target) => (
          <li key={target.repoId} className="flex justify-between gap-4">
            <span className="break-all">{target.name}</span>
            <span className="whitespace-nowrap text-[var(--arc-text-secondary)]">{countOf(target, includeParked)}</span>
          </li>
        ))}
      </ul>
      <ParkedChoice count={parked} parkedOnly={parkedOnly} ticked={ticked} onTick={setTicked} />
    </Shell>
  );
}

function CleanUpReport({ result, onClose }: Readonly<{ result: CleanUpResult; onClose: () => void }>) {
  const { kept, failed } = result;
  const failures = failed.length > 0 ? `Could not clean up ${failed.map((f) => f.repo).join(', ')}.` : '';
  return (
    <Shell
      open
      onClose={onClose}
      title={cleanUpSummary(result)}
      description={failures || 'These worktrees were kept.'}
      footer={<AlertDialogAction className={ACTION_CLASS}>Close</AlertDialogAction>}
    >
      <ul className="flex flex-col gap-2">
        {failed.map(({ repo, why }) => (
          <li key={repo}>
            <span className="font-medium">{repo}</span>: {why}
          </li>
        ))}
        {kept.map(({ repo, path, reason }) => (
          <li key={`${repo} ${path}`}>
            <span className="font-medium">{repo}</span>: {reason}
            <span className="block break-all text-[11px] text-[var(--arc-text-tertiary)]">{path}</span>
          </li>
        ))}
      </ul>
    </Shell>
  );
}

/**
 * "Clean up (N)": removes the landed and orphaned worktrees of the given rows'
 * repositories, after one confirmation. With only spare parked ones it reads
 * "Clean up (N parked)" and removes those. `repoName` says in the label that the
 * rows are one repository's. Hidden while there are neither.
 */
export function CleanUp({ rows, repoName, onDone }: Readonly<{
  rows: ReadonlyArray<Familiar>;
  repoName?: string;
  onDone: () => void;
}>) {
  // The repositories as they were when the confirmation was opened.
  const [asked, setAsked] = useState<CleanUpTarget[] | null>(null);
  const [running, setRunning] = useState(false);
  const [report, setReport] = useState<CleanUpResult | null>(null);
  const targets = cleanUpTargets(rows);
  const stale = totalStale(targets);
  const parked = totalParked(targets);

  const run = async (chosen: CleanUpTarget[], includeParked: boolean) => {
    setAsked(null);
    setRunning(true);
    const result = await runCleanUp(chosen, includeParked);
    setRunning(false);
    if (result.kept.length + result.failed.length > 0) setReport(result);
    else toast.success(cleanUpSummary(result));
    onDone();
  };

  return (
    <>
      {stale + parked > 0 && (
        <button type="button" disabled={running} onClick={() => setAsked(targets)} className={`${toolbarToggle(false)} !h-7 !px-2.5 !text-xs`}>
          {repoName === undefined ? LABEL : `${LABEL} ${repoName}`} ({stale > 0 ? stale : `${parked} parked`})
        </button>
      )}
      {asked && <ConfirmCleanUp targets={asked} onCancel={() => setAsked(null)} onConfirm={(parked) => void run(asked, parked)} />}
      {report && <CleanUpReport result={report} onClose={() => setReport(null)} />}
    </>
  );
}
