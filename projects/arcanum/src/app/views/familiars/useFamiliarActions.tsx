import { useMemo, type ReactNode } from 'react';
import { toast } from 'sonner';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, ApiError, SESSION_LIVE_CODE, type Familiar, type ResumeResponse, type Session, type WorktreeInfo } from '../../api/client';
import { bulkRemoveConfirmation, removeWorktreesInBulk, reportBulkRemoval, worktreeNeedsForce, type BulkRemovalFailure } from '../../components/familiar/bulkRemoval';
import { familiarName, familiarPath } from '../../components/familiar/familiarRows';
import { appSessionLink } from '../../components/familiar/RowActionButton';
import { askDock } from '../../components/jobs/sessionDock';
import { PRUNE_IGNORED_FILES } from '../../lib/familiar-constants';
import { openedWindow } from '../../lib/openedWindow';
import { UNKNOWN_ERROR_MID_SENTENCE, errorMessage } from '../../lib/errorMessage';

/** What a Familiars presenter calls back into. */
export interface FamiliarActions {
  /** Open a terminal in the row's worktree. */
  onOpenTerminal: (row: Familiar) => void;
  /** Open the row's terminal session, or say where it is running. */
  onOpenSession: (row: Familiar) => void;
  /** What Open does for the row's session, wherever it runs. */
  onOpen: (row: Familiar) => void;
  /** Copy the row's directory to the clipboard. */
  onCopyPath: (row: Familiar) => void;
  /** Remove the row's worktree, after confirmation. */
  onRemove: (row: Familiar) => void;
  /**
   * Remove several rows' worktrees after one confirmation. Gives the ids of the
   * rows whose removal failed, or nothing when it was not confirmed.
   */
  onRemoveMany: (rows: ReadonlyArray<Familiar>, force: boolean) => Promise<ReadonlySet<string> | undefined>;
  /** Prune one repository's stale worktrees, after confirmation. */
  onPrune: (repoId: string, repoName: string) => void;
}

type Confirm = ReturnType<typeof useConfirmDialog>[1];

/** Runs one action, reporting a failure as `<failure>: <why>`. */
async function attempt(failure: string, run: () => Promise<void>): Promise<void> {
  try {
    await run();
  } catch (err) {
    toast.error(`${failure}: ${errorMessage(err, UNKNOWN_ERROR_MID_SENTENCE)}`);
  }
}

/** What the terminal action reads of a row. */
export interface TerminalTarget {
  repoId?: string;
  worktree?: Pick<WorktreeInfo, 'isMain' | 'path'>;
}

/** Opens a terminal in the row's worktree, saying so or why not. */
export async function openTerminal({ repoId, worktree }: TerminalTarget): Promise<void> {
  if (!repoId || !worktree) return;
  await attempt('Failed to open terminal', async () => {
    const { terminal } = await api.openTerminal(repoId, worktree.isMain ? undefined : worktree.path);
    toast.success(openedWindow(terminal));
  });
}

/** Asks for the row's worktree in the editor; the main checkout is the repository. */
export function openInEditor(repoId: string, worktree: TerminalTarget['worktree']) {
  return worktree && !worktree.isMain ? api.openWorktreeInEditor(repoId, worktree.path) : api.openRepoInEditor(repoId);
}

async function reportResume({ method, terminal, command }: ResumeResponse): Promise<void> {
  if (method === 'terminal-emulator') {
    toast.success(openedWindow(terminal));
    return;
  }
  await navigator.clipboard.writeText(command ?? '');
  toast.success('No terminal window could be opened. The command to resume the session is on the clipboard');
}

/**
 * Opens a terminal session: resumes one that has ended in a terminal window, or
 * copies the command to do so. For one that is still running the server says
 * where, because a second process must not start on it.
 */
export async function openSession({ session }: Readonly<{ session?: Pick<Session, 'id'> }>): Promise<void> {
  if (!session) return;
  await attempt('Failed to open session', async () => {
    try {
      await reportResume(await api.resumeSession(session.id));
    } catch (err) {
      if (!(err instanceof ApiError) || err.code !== SESSION_LIVE_CODE) throw err;
      toast.info(err.message);
    }
  });
}

/** Follows a link a button cannot hold, such as the desktop app's own. */
function followLink(href: string): void {
  const link = document.createElement('a');
  link.href = href;
  link.click();
}

/** Opens the row's session: in the page's terminal when a job runs it, in the desktop app when that does, else as `openSession` does. */
export function openFamiliar(row: Familiar): void {
  const { session, job } = row;
  if (job) {
    askDock('open', job);
    return;
  }
  if (!session) return;
  if (session.hostSessionId) followLink(appSessionLink(session.hostSessionId));
  else void openSession(row);
}

async function copyPath(row: Familiar): Promise<void> {
  const path = familiarPath(row);
  if (!path) return;
  await attempt('Copy failed', async () => {
    await navigator.clipboard.writeText(path);
    toast.success('Path copied');
  });
}

async function remove(row: Familiar, confirm: Confirm, reload: () => void): Promise<void> {
  const { repoId, worktree } = row;
  if (!repoId || !worktree) return;
  const force = worktreeNeedsForce(worktree);
  const warning = force ? ' It has uncommitted changes or is locked and will be force-removed.' : '';
  const confirmed = await confirm({
    title: 'Remove Worktree',
    description: `Remove worktree "${familiarName(row)}" at ${worktree.path}?${warning} The branch itself is not deleted.`,
    confirmLabel: 'Remove',
    variant: 'destructive',
  });
  if (!confirmed) return;
  await attempt('Remove failed', async () => {
    await api.removeWorktree(repoId, worktree.path, force);
    toast.success(`Removed worktree ${familiarName(row)}`);
    reload();
  });
}

type Removable = Familiar & { repoId: string; worktree: NonNullable<Familiar['worktree']> };

const hasWorktree = (row: Familiar): row is Removable => Boolean(row.repoId && row.worktree);

/** One repository at a time, with the bulk helper. */
async function removeByRepo(rows: ReadonlyArray<Removable>, force: boolean) {
  const byRepo = new Map<string, Removable[]>();
  for (const row of rows) byRepo.set(row.repoId, [...(byRepo.get(row.repoId) ?? []), row]);

  let removed = 0;
  const failures: BulkRemovalFailure[] = [];
  const failed = new Set<string>();
  for (const [repoId, group] of byRepo) {
    const result = await removeWorktreesInBulk(repoId, group.map((row) => row.worktree), force);
    removed += result.removed;
    failures.push(...result.failures);
    const paths = new Set(result.failures.map((failure) => failure.path));
    for (const row of group) if (paths.has(row.worktree.path)) failed.add(row.id);
  }
  return { removed, failures, failed };
}

async function removeMany(rows: ReadonlyArray<Familiar>, force: boolean, confirm: Confirm, reload: () => void) {
  const targets = rows.filter(hasWorktree);
  if (targets.length === 0) return undefined;
  if (!(await confirm(bulkRemoveConfirmation(targets.map((row) => row.worktree), force)))) return undefined;
  const { removed, failures, failed } = await removeByRepo(targets, force);
  reportBulkRemoval(removed, failures);
  reload();
  return failed;
}

async function prune(repoId: string, repoName: string, confirm: Confirm, reload: () => void): Promise<void> {
  const confirmed = await confirm({
    title: 'Prune Stale Worktrees',
    description: `Remove the landed and orphaned worktrees of ${repoName}? Worktrees with a live session are kept. ${PRUNE_IGNORED_FILES}`,
    confirmLabel: 'Prune',
  });
  if (!confirmed) return;
  await attempt('Prune failed', async () => {
    const { removed, skipped } = await api.pruneWorktrees(repoId);
    toast.success(`Pruned ${removed.length}, skipped ${skipped.length}`);
    reload();
  });
}

/** A familiar's actions, and the confirmation dialog the view has to render. */
export function useFamiliarActions(reload: () => void): { actions: FamiliarActions; dialog: ReactNode } {
  const [dialog, confirm] = useConfirmDialog();
  const actions = useMemo<FamiliarActions>(
    () => ({
      onOpenTerminal: (row) => void openTerminal(row),
      onOpenSession: (row) => void openSession(row),
      onOpen: openFamiliar,
      onCopyPath: (row) => void copyPath(row),
      onRemove: (row) => void remove(row, confirm, reload),
      onRemoveMany: (rows, force) => removeMany(rows, force, confirm, reload),
      onPrune: (repoId, repoName) => void prune(repoId, repoName, confirm, reload),
    }),
    [confirm, reload],
  );
  return { actions, dialog };
}
