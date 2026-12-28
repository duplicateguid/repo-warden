import { authHeaders, fetchWithAuth } from '../lib/authToken';
import { API_BASE, ApiError, request, STATS_PATH } from './request';
import type { UsageReport } from './types/usage';

export const usageApi = {
  getUsageReport(days: number): Promise<UsageReport> {
    return request<UsageReport>(`${STATS_PATH}?days=${days}`);
  },

  async resetUsage(): Promise<void> {
    const res = await fetchWithAuth(`${API_BASE}${STATS_PATH}`, { method: 'DELETE', headers: authHeaders() });
    if (!res.ok) throw new ApiError(res.status, res.statusText);
  },
};
