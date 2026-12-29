import { request } from './request';
import type { BulkPRResult, BulkPRTarget, PRBadges, PRInfo, SearchPRInfo } from './types/pullRequests';

export const pullRequestsApi = {
  getRepoPR(id: string, branch?: string): Promise<{ pr: PRInfo | null }> {
    const q = branch ? `?branch=${encodeURIComponent(branch)}` : '';
    return request<{ pr: PRInfo | null }>(`/repos/${encodeURIComponent(id)}/pr${q}`);
  },

  listPRBadges(): Promise<{ badges: PRBadges }> {
    return request<{ badges: PRBadges }>('/prs/badges');
  },

  listAssignedPRs(refresh?: boolean): Promise<{ prs: SearchPRInfo[]; trackedRepos: string[] }> {
    const query = refresh ? '?refresh=true' : '';
    return request<{ prs: SearchPRInfo[]; trackedRepos: string[] }>(`/prs${query}`);
  },

  bulkPRAction(action: 'auto-approve' | 'auto-complete', prs: BulkPRTarget[]): Promise<{ results: BulkPRResult[] }> {
    return request<{ results: BulkPRResult[] }>('/prs/bulk-action', {
      method: 'POST',
      body: JSON.stringify({ action, prs }),
    });
  },
};
