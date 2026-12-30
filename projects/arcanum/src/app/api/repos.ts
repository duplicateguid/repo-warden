import { request } from './request';
import type { AmendResponse, DocsState, RebaseAssistResponse, RefreshStatus, RepoLabel, RepoSyncRequest, Repository, ScanResult, SyncResponse, TerminalRequest, TerminalResponse } from './types/repos';

export const reposApi = {
  listRepos(): Promise<Repository[]> {
    return request<Repository[]>('/repos');
  },

  /** Every stored card label, keyed by repo id. */
  getRepoLabels(): Promise<Record<string, RepoLabel>> {
    return request<Record<string, RepoLabel>>('/repo-labels');
  },

  /** Set or clear parts of a repo's card label; an absent field is left alone. */
  updateRepoLabel(repoId: string, patch: Partial<RepoLabel>): Promise<RepoLabel> {
    return request<RepoLabel>(`/repos/${encodeURIComponent(repoId)}/label`, { method: 'PUT', body: JSON.stringify(patch) });
  },

  /** Ask the configured AI CLI to suggest a card label for a repo. */
  suggestRepoLabel(repoId: string): Promise<RepoLabel> {
    return request<RepoLabel>(`/repos/${encodeURIComponent(repoId)}/label/suggest`, { method: 'POST' });
  },

  getDocsStatus(): Promise<DocsState> {
    return request<DocsState>('/docs');
  },

  /** Serve a repo's docs with hugo, stopping any docs server already running. */
  startDocs(repoId: string): Promise<DocsState> {
    return request<DocsState>(`/repos/${encodeURIComponent(repoId)}/docs`, { method: 'POST' });
  },

  stopDocs(): Promise<DocsState> {
    return request<DocsState>('/docs', { method: 'DELETE' });
  },

  deleteRepo(id: string): Promise<{ deleted: string }> {
    return request<{ deleted: string }>(`/repos/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  },

  getRepoStatus(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/status`);
  },

  pullRepo(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/pull`, {
      method: 'POST',
    });
  },

  switchToSSH(id: string): Promise<Repository> {
    return request<Repository>(`/repos/${encodeURIComponent(id)}/switch-to-ssh`, {
      method: 'POST',
    });
  },

  scan(path?: string): Promise<ScanResult> {
    return request<ScanResult>('/scan', {
      method: 'POST',
      body: path ? JSON.stringify({ path }) : '{}',
    });
  },

  getRefreshStatus(): Promise<RefreshStatus> {
    return request<RefreshStatus>('/refresh-status');
  },

  /** Open a terminal in the main checkout, or in the worktree at `worktreePath`. */
  openTerminal(id: string, worktreePath?: string): Promise<TerminalResponse> {
    const body: TerminalRequest | undefined = worktreePath ? { path: worktreePath } : undefined;
    return request<TerminalResponse>(`/repos/${encodeURIComponent(id)}/terminal`, {
      method: 'POST',
      body: body && JSON.stringify(body),
    });
  },

  getLastCommit(id: string): Promise<{ message: string }> {
    return request<{ message: string }>(`/repos/${encodeURIComponent(id)}/last-commit`);
  },

  amendRepo(id: string, options?: { push?: boolean; message?: string }): Promise<AmendResponse> {
    return request<AmendResponse>(`/repos/${encodeURIComponent(id)}/amend`, {
      method: 'POST',
      body: JSON.stringify({ push: options?.push ?? true, message: options?.message ?? '' }),
    });
  },

  syncRepo(id: string, options?: RepoSyncRequest): Promise<SyncResponse> {
    return request<SyncResponse>(`/repos/${encodeURIComponent(id)}/sync`, {
      method: 'POST',
      body: options && JSON.stringify(options),
    });
  },

  /** The assisted rebase of a repo; no `job` when there has been none since the server started. */
  getRebaseAssist(id: string): Promise<RebaseAssistResponse> {
    return request<RebaseAssistResponse>(`/repos/${encodeURIComponent(id)}/rebase-assist`);
  },

  /** Stop the agent of a repo. Answers before the rebase is rolled back. */
  cancelRebaseAssist(id: string): Promise<RebaseAssistResponse> {
    return request<RebaseAssistResponse>(`/repos/${encodeURIComponent(id)}/rebase-assist`, { method: 'DELETE' });
  },
};
