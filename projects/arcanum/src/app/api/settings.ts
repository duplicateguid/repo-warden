import { request } from './request';
import type { AppConfig, CopilotModels } from './types/settings';

export const settingsApi = {
  getConfig(): Promise<AppConfig> {
    return request<AppConfig>('/config');
  },

  updateConfig(config: Partial<AppConfig>): Promise<AppConfig> {
    return request<AppConfig>('/config', {
      method: 'PUT',
      body: JSON.stringify(config),
    });
  },

  getCopilotModels(): Promise<CopilotModels> {
    return request<CopilotModels>('/copilot/models');
  },

  getChangelog(tag?: string): Promise<{ body: string }> {
    const params = tag ? `?tag=${encodeURIComponent(tag)}` : '';
    return request<{ body: string }>(`/version/changelog${params}`);
  },

  forceUpdate(): Promise<{ status: string; version: string }> {
    return request<{ status: string; version: string }>('/update', {
      method: 'POST',
    });
  },

  getVersion(): Promise<{ version: string }> {
    return request<{ version: string }>('/version');
  },
};
