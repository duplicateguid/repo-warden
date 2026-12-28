import { request } from './request';
import type { RepoSession } from './types/sessions';

export const sessionsApi = {
  // Session persistence
  getSession(id: string): Promise<RepoSession> {
    return request<RepoSession>(`/repos/${encodeURIComponent(id)}/session`);
  },

  getRecentSession(id: string, n = 10): Promise<RepoSession> {
    return request<RepoSession>(`/repos/${encodeURIComponent(id)}/session/recent?n=${n}`);
  },

  clearSession(id: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(id)}/session`, {
      method: 'DELETE',
    });
  },
};
