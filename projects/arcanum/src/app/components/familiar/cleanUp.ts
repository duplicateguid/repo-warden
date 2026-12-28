/**
 * The page-wide clean-up: which repositories have stale or spare parked
 * worktrees, and the runs of the per-repository prune that remove them.
 */
import { api, type Familiar, type PruneSkip } from '../../api/client';
import { familiarGroups, isPrunable } from './familiarRows';
import { UNKNOWN_ERROR_MID_SENTENCE, errorMessage } from '../../lib/errorMessage';

export interface CleanUpTarget {
  repoId: string;
  /** Told apart by id when two repositories share a name. */
  name: string;
  /** Landed and orphaned worktrees. */
  stale: number;
  /** Parked worktrees with nothing to lose. */
  parked: number;
}

export interface CleanUpResult {
  removed: number;
  kept: Array<PruneSkip & { repo: string }>;
  failed: Array<{ repo: string; why: string }>;
}

const isSpareParked = ({ state, session, worktree, nothingToLose }: Familiar) =>
  state === 'parked' && Boolean(nothingToLose && worktree) && !session;

/** Every repository with a worktree that a clean-up could remove. */
export function cleanUpTargets(rows: ReadonlyArray<Familiar>): CleanUpTarget[] {
  return familiarGroups(rows.filter((row) => row.repoId), [], 'repo')
    .map((group) => ({
      repoId: group.repoId as string,
      name: group.name,
      stale: group.rows.filter(isPrunable).length,
      parked: group.rows.filter(isSpareParked).length,
    }))
    .filter((target) => target.stale + target.parked > 0);
}

/** The repositories a run calls: without `includeParked`, those with stale worktrees only. */
export function chosenTargets(targets: ReadonlyArray<CleanUpTarget>, includeParked: boolean): CleanUpTarget[] {
  return targets.filter((target) => includeParked || target.stale > 0);
}

export const totalStale = (targets: ReadonlyArray<CleanUpTarget>) => targets.reduce((sum, t) => sum + t.stale, 0);

export const totalParked = (targets: ReadonlyArray<CleanUpTarget>) => targets.reduce((sum, t) => sum + t.parked, 0);

/** Prunes one repository after another; a failure is recorded and the rest still run. */
export async function runCleanUp(targets: ReadonlyArray<CleanUpTarget>, includeParked: boolean): Promise<CleanUpResult> {
  const result: CleanUpResult = { removed: 0, kept: [], failed: [] };
  for (const { repoId, name } of chosenTargets(targets, includeParked)) {
    try {
      const { removed, skipped } = await api.pruneWorktrees(repoId, { includeParked });
      result.removed += removed.length;
      result.kept.push(...skipped.map((skip) => ({ ...skip, repo: name })));
    } catch (err) {
      result.failed.push({ repo: name, why: errorMessage(err, UNKNOWN_ERROR_MID_SENTENCE) });
    }
  }
  return result;
}

export const cleanUpSummary = ({ removed, kept }: CleanUpResult) => `Removed ${removed}, kept ${kept.length}`;
