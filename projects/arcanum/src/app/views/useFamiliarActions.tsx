import { useMemo, type ReactNode } from 'react';
import { toast } from 'sonner';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, ApiError, SESSION_LIVE_CODE, type Familiar, type ResumeResponse, type Session, type WorktreeInfo } from '../api/client';
import { familiarName, familiarPath } from '../components/familiar/familiarRows';
import { appSessionLink } from '../components/familiar/RowActionButton';
import { PRUNE_IGNORED_FILES } from '../lib/familiar-constants';
import { openedWindow } from '../lib/openedWindow';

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
  /** Prune one repository's stale worktrees, after confirmation. */
  onPrune: (repoId: string, repoName: string) => void;
}

type Confirm = ReturnType<typeof useConfirmDialog>[1];

const errorText = (err: unknown) => (err instanceof Error ? err.message : 'unknown error');

/** Runs one action, reporting a failure as `<failure>: <why>`. */
async function attempt(failure: string, run: () => Promise<void>): Promise<void> {
  try {
    await run();
  } catch (err) {
    toast.error(`${failure}: ${errorText(err)}`);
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

/** Opens the row's session: in the desktop app when it runs it, else as `openSession` does. */
export function openFamiliar(row: Familiar): void {
  const { session } = row;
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

/** Whether removing the worktree needs `--force` (dirty, conflicted or locked). */
function needsForce({ worktree }: Familiar): boolean {
  if (!worktree) return false;
  return worktree.uncommittedChanges > 0 || worktree.locked || worktree.status === 'conflict';
}

async function remove(row: Familiar, confirm: Confirm, reload: () => void): Promise<void> {
  const { repoId, worktree } = row;
  if (!repoId || !worktree) return;
  const force = needsForce(row);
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
      onPrune: (repoId, repoName) => void prune(repoId, repoName, confirm, reload),
    }),
    [confirm, reload],
  );
  return { actions, dialog };
}
