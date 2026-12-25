import { describe, expect, it } from 'vitest';

import { defaultPRDisplayFields } from './PRBadge';
import { deriveSettingsState, formatClusterPollInterval, formatRefreshInterval } from './SettingsContent';
import type { AppConfig, PRDisplayFields } from '../api/client';

describe('formatClusterPollInterval', () => {
  it('reports disabled when the interval is zero', () => {
    expect(formatClusterPollInterval(0)).toBe('Disabled');
  });

  it('reports seconds when under a minute', () => {
    expect(formatClusterPollInterval(30)).toBe('Every 30s');
  });

  it('reports whole minutes at or above a minute', () => {
    expect(formatClusterPollInterval(60)).toBe('Every 1 min');
    expect(formatClusterPollInterval(150)).toBe('Every 2 min');
  });
});

describe('formatRefreshInterval', () => {
  it.each([
    [0, 'Disabled'],
    [30, 'Every 30 minutes'],
    [90, 'Every 1h 30m'],
    [120, 'Every 2 hours'],
  ])('formats %i minutes as %s', (minutes, expected) => {
    expect(formatRefreshInterval(minutes)).toBe(expected);
  });
});

function makeAppConfig(overrides: Partial<AppConfig> = {}): AppConfig {
  return {
    repos: [],
    scan_roots: [],
    pinned_repos: [],
    server_port: 8420,
    refresh_interval: 30,
    max_session_size_mb: 2,
    terminal_emulator: '',
    pr_display: defaultPRDisplayFields,
    cluster_poll_interval: 300,
    theme: 'system',
    ...overrides,
  };
}

describe('deriveSettingsState', () => {
  const customPRDisplay: PRDisplayFields = {
    review_decision: true,
    ci_status: false,
    diff_stats: true,
    age: false,
    target_branch: true,
    draft: false,
  };

  it.each([
    {
      name: 'uses configured terminal, polling, and pull-request settings',
      cfg: makeAppConfig({
        terminal_emulator: 'ghostty',
        refresh_interval: 45,
        cluster_poll_interval: 60,
        server_port: 9000,
        max_session_size_mb: 5,
        pr_display: customPRDisplay,
        pr_layout: 'b',
        pr_cache_ttl_minutes: 15,
        pr_expanded_view: true,
      }),
      expected: {
        terminalEmulator: 'ghostty',
        copilotModel: 'claude-opus-5',
        refreshInterval: 45,
        clusterPollInterval: 60,
        serverPort: 9000,
        sessionSizeMB: 5,
        prDisplay: customPRDisplay,
        prLayout: 'b',
        prCacheTTL: 15,
        prExpanded: true,
        prevConfig: { terminal: 'ghostty', port: 9000 },
      },
    },
    {
      name: 'falls back when optional settings are absent',
      cfg: makeAppConfig({
        terminal_emulator: undefined,
        refresh_interval: undefined,
        cluster_poll_interval: undefined,
        server_port: 0,
        max_session_size_mb: undefined,
        pr_display: undefined,
        pr_layout: undefined,
        pr_cache_ttl_minutes: undefined,
        pr_expanded_view: undefined,
      } as Partial<AppConfig>),
      expected: {
        terminalEmulator: '',
        copilotModel: 'claude-opus-5',
        refreshInterval: 30,
        clusterPollInterval: 300,
        serverPort: 8420,
        sessionSizeMB: 2,
        prDisplay: defaultPRDisplayFields,
        prLayout: 'current',
        prCacheTTL: 120,
        prExpanded: false,
        prevConfig: { terminal: '', port: 8420 },
      },
    },
  ])('$name', ({ cfg, expected }) => {
    expect(deriveSettingsState(cfg)).toEqual(expected);
  });
});
