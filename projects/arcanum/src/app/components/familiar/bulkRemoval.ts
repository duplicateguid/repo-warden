/**
 * Removing several worktrees at once: the requests, the words of the
 * confirmation and the report. Shared by the Familiars page and a repository's
 * worktrees.
 */
import { toast } from 'sonner';
import { api, type RepoWorktree, type WorktreeInfo } from '../../api/client';
import { worktreeLabel } from './WorktreesTable';

/** Whether removing the worktree needs `--force` (dirty, conflicted or locked). */
export function worktreeNeedsForce(wt: Pick<WorktreeInfo, 'uncommittedChanges' | 'locked' | 'status'>): boolean {
  return wt.uncommittedChanges > 0 || wt.locked || wt.status === 'conflict';
}

/** A worktree that could not be removed, and why. */
export interface BulkRemovalFailure {
  path: string;
  label: string;
  message: string;
}

/** Outcome of a bulk worktree removal. */
export type BulkWorktreeRemoval = {
  removed: number;
  failures: BulkRemovalFailure[];
  /** The repo's worktree list after the last successful removal, if any. */
  worktrees: RepoWorktree[] | null;
};

/**
 * Removes worktrees one at a time: `git worktree remove` rewrites shared
 * metadata in the main repo, so parallel removals would race each other. A
 * failure never stops the rest, so one stubborn worktree cannot block a batch.
 */
export async function removeWorktreesInBulk(
  repoId: string,
  targets: ReadonlyArray<WorktreeInfo>,
  force: boolean,
): Promise<BulkWorktreeRemoval> {
  const result: BulkWorktreeRemoval = { removed: 0, failures: [], worktrees: null };
  for (const wt of targets) {
    try {
      const { worktrees } = await api.removeWorktree(repoId, wt.path, force);
      result.worktrees = worktrees;
      result.removed++;
    } catch (e) {
      result.failures.push({ path: wt.path, label: worktreeLabel(wt), message: (e as Error).message });
    }
  }
  return result;
}

const counted = (count: number) => `${count} ${count === 1 ? 'worktree' : 'worktrees'}`;

/** Confirmation copy for a bulk removal, spelling out what force will discard. */
export function bulkRemoveDescription(targets: ReadonlyArray<WorktreeInfo>, force: boolean): string {
  const count = counted(targets.length);
  const risky = targets.filter(worktreeNeedsForce).length;
  if (force) {
    const loss = risky > 0
      ? ` ${risky} of them ${risky === 1 ? 'has' : 'have'} uncommitted changes or ${risky === 1 ? 'is' : 'are'} locked — that work will be permanently discarded.`
      : '';
    return `Force-remove ${count}?${loss} Branches are not deleted.`;
  }
  const skip = risky > 0
    ? ` ${risky} with uncommitted changes or a lock will be skipped — use Force remove for those.`
    : '';
  return `Remove ${count}?${skip} Branches are not deleted.`;
}

/** The destructive confirmation asked before a bulk removal. */
export function bulkRemoveConfirmation(targets: ReadonlyArray<WorktreeInfo>, force: boolean) {
  return {
    title: force ? 'Force Remove Worktrees' : 'Remove Worktrees',
    description: bulkRemoveDescription(targets, force),
    confirmLabel: force ? 'Force remove' : 'Remove',
    variant: 'destructive' as const,
  };
}

/** Says how many worktrees went, and which did not and why. */
export function reportBulkRemoval(removed: number, failures: ReadonlyArray<BulkRemovalFailure>): void {
  if (removed > 0) toast.success(`Removed ${counted(removed)}`);
  if (failures.length > 0) {
    toast.error(`Failed to remove ${failures.length}: ${failures.map((f) => `${f.label} (${f.message})`).join('; ')}`);
  }
}
