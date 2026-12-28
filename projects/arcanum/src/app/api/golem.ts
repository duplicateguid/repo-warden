import { request } from './request';
import type { GolemClustersResponse, GolemStatsResponse } from './types/golem';

export const golemApi = {
  getGolemStats(repoId: string, days: number): Promise<GolemStatsResponse> {
    return request<GolemStatsResponse>(`/repos/${encodeURIComponent(repoId)}/golem-stats?days=${days}`);
  },

  getGolemClusters(): Promise<GolemClustersResponse> {
    return request<GolemClustersResponse>('/golem/clusters');
  },
};
