import { request } from './request';
import type {
  BulkPRActionResponse,
  BulkPRTarget,
  PRBadgesResponse,
  PRInfo,
  PRListResponse,
} from './types/pullRequests';

export const pullRequestsApi = {
  getRepoPR(id: string, branch?: string): Promise<{ pr: PRInfo | null }> {
    const q = branch ? `?branch=${encodeURIComponent(branch)}` : '';
    return request<{ pr: PRInfo | null }>(`/repos/${encodeURIComponent(id)}/pr${q}`);
  },

  listPRBadges(): Promise<PRBadgesResponse> {
    return request<PRBadgesResponse>('/prs/badges');
  },

  listAssignedPRs(refresh?: boolean): Promise<PRListResponse> {
    const query = refresh ? '?refresh=true' : '';
    return request<PRListResponse>(`/prs${query}`);
  },

  bulkPRAction(action: 'auto-approve' | 'auto-complete', prs: BulkPRTarget[]): Promise<BulkPRActionResponse> {
    return request<BulkPRActionResponse>('/prs/bulk-action', {
      method: 'POST',
      body: JSON.stringify({ action, prs }),
    });
  },
};
