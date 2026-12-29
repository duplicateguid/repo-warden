import { request } from './request';
import type { FamiliarsResponse, PruneResponse, RepoWorktree, ResumeResponse } from './types/familiars';

// The `ApiError.code` of a refusal to resume a session that is still running.
export { SESSION_LIVE_CODE } from './generated/familiarValues';

export const familiarsApi = {
  listWorktrees(id: string): Promise<{ worktrees: RepoWorktree[] }> {
    return request<{ worktrees: RepoWorktree[] }>(`/repos/${encodeURIComponent(id)}/worktrees`);
  },

  removeWorktree(id: string, path: string, force: boolean): Promise<{ worktrees: RepoWorktree[] }> {
    return request<{ worktrees: RepoWorktree[] }>(`/repos/${encodeURIComponent(id)}/worktrees`, {
      method: 'DELETE',
      body: JSON.stringify({ path, force }),
    });
  },

  /** `includeParked` also removes the parked worktrees with `nothingToLose`. */
  pruneWorktrees(id: string, options: { includeParked?: boolean } = {}): Promise<PruneResponse> {
    return request<PruneResponse>(`/repos/${encodeURIComponent(id)}/worktrees/prune`, {
      method: 'POST',
      ...(options.includeParked && { body: JSON.stringify({ includeParked: true }) }),
    });
  },

  /** Every live session and linked worktree across the tracked repos. */
  listFamiliars(): Promise<FamiliarsResponse> {
    return request<FamiliarsResponse>('/familiars');
  },

  /** Re-read the session registry and every tracked repository's worktrees. */
  refreshFamiliars(): Promise<void> {
    return request<void>('/familiars/refresh', { method: 'POST' });
  },

  /** Resume a session that has ended; a live one is refused with SESSION_LIVE_CODE. */
  resumeSession(sessionId: string): Promise<ResumeResponse> {
    return request<ResumeResponse>(`/familiars/${encodeURIComponent(sessionId)}/resume`, {
      method: 'POST',
    });
  },
};
