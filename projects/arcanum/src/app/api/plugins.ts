import { request } from './request';
import type { AspectInfo, Cantrip, CantripResult, RuneInfo } from './types/plugins';

export const pluginsApi = {
  runCantrip(name: string, repo: string): Promise<{ results: CantripResult[] }> {
    return request<{ results: CantripResult[] }>(`/cantrips/${encodeURIComponent(name)}/run`, {
      method: 'POST',
      body: JSON.stringify({ repo }),
    });
  },

  getCantrips(): Promise<Record<string, Cantrip>> {
    return request<Record<string, Cantrip>>('/cantrips');
  },

  checkCantripAvailability(repo: string): Promise<{ availability: Record<string, boolean> }> {
    return request<{ availability: Record<string, boolean> }>('/cantrips/availability', {
      method: 'POST',
      body: JSON.stringify({ repo }),
    });
  },

  listRunes(): Promise<{ runes: RuneInfo[] }> {
    return request<{ runes: RuneInfo[] }>('/runes');
  },

  listAspects(): Promise<{ aspects: AspectInfo[] }> {
    return request<{ aspects: AspectInfo[] }>('/aspects');
  },
};
