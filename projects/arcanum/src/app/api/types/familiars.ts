import type { Familiar as ListedFamiliar, FamiliarsResponse as ListedFamiliars, WorktreeInfo } from '../generated/familiars';
import type { Job } from '../generated/jobs';

export type {
  Cleanup,
  Origin,
  PRRef,
  PruneResponse,
  PruneSkip,
  RepoWorktree,
  ResumeResponse,
  Session,
  SessionStatus,
  WorktreeInfo,
} from '../generated/familiars';

/** One row of the Sessions tab. */
export interface Familiar extends ListedFamiliar {
  /**
   * The job of an agent session that Arcanum runs, or ran: see `withSessionJobs`,
   * which adds it on the page. The server never sends it.
   */
  job?: Job;
}

export interface FamiliarsResponse extends ListedFamiliars {
  rows: Familiar[];
  unattached: Familiar[];
}

/** A worktree with its upstream and commit details, which every listing has. */
export type WorktreeDetail = WorktreeInfo;
