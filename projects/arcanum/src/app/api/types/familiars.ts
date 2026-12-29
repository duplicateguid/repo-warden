import type { WorktreeInfo } from '../generated/familiars';

export type {
  Cleanup,
  Familiar,
  FamiliarsResponse,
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

/** A worktree with its upstream and commit details, which every listing has. */
export type WorktreeDetail = WorktreeInfo;
