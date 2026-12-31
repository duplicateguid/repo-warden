// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { defaultPRDisplayFields } from '../PRBadge';
import { buildClaudeModelOptions, buildCopilotModelOptions, changesRepoList, deriveSettingsState, formatClusterPollInterval, formatRefreshInterval, getAgentCli, getCopilotSourceNotice, isCopilotModelStale, pluralize } from './settingsValues';
import type { AppConfig, PRDisplayFields } from '../../api/client';

describe('changesRepoList', () => {
  it.each<[Partial<AppConfig>, boolean]>([
    [{ repos: [] }, true],
    [{ pinned_repos: [] }, true],
    [{ auto_sync_excluded_repos: [] }, true],
    [{ pr_display: defaultPRDisplayFields }, true],
    [{ scan_roots: [] }, false],
    [{ server_port: 9000 }, false],
    [{ refresh_interval: 0 }, false],
    [{ cluster_poll_interval: 0 }, false],
    [{ max_session_size_mb: 0 }, false],
    [{ terminal_emulator: 'kitty' }, false],
    [{ editor: 'zed' }, false],
    [{ worktree_auto_prune: true }, false],
    [{ auto_update: false }, false],
    [{ agent_cli: 'claude' }, false],
    [{ claude: { model: 'default' } }, false],
    [{ copilot: { model: 'auto' } }, false],
    [{ pr_layout: 'b' }, false],
    [{ pr_expanded_view: true }, false],
    [{ pr_cache_ttl_minutes: 5 }, false],
    [{}, false],
  ])('for %j answers %s', (partial, expected) => {
    expect(changesRepoList(partial)).toBe(expected);
  });
});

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
        editor: 'zed',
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
        editor: 'zed',
        copilotModel: 'claude-opus-5',
        refreshInterval: 45,
        clusterPollInterval: 60,
        serverPort: 9000,
        sessionSizeMB: 5,
        prDisplay: customPRDisplay,
        prLayout: 'b',
        prCacheTTL: 15,
        prExpanded: true,
        prevConfig: { terminal: 'ghostty', editor: 'zed', port: 9000 },
      },
    },
    {
      name: 'falls back when optional settings are absent',
      cfg: makeAppConfig({
        terminal_emulator: undefined,
        editor: undefined,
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
        editor: '',
        copilotModel: 'claude-opus-5',
        refreshInterval: 30,
        clusterPollInterval: 300,
        serverPort: 8420,
        sessionSizeMB: 2,
        prDisplay: defaultPRDisplayFields,
        prLayout: 'current',
        prCacheTTL: 120,
        prExpanded: false,
        prevConfig: { terminal: '', editor: '', port: 8420 },
      },
    },
  ])('$name', ({ cfg, expected }) => {
    expect(deriveSettingsState(cfg)).toEqual(expected);
  });
});

describe('pluralize', () => {
  it('returns the singular form for exactly one', () => {
    expect(pluralize(1, 'repo')).toBe('repo');
  });

  it('returns the default plural form for zero and many', () => {
    expect(pluralize(0, 'repo')).toBe('repos');
    expect(pluralize(2, 'repo')).toBe('repos');
  });

  it('uses an explicit irregular plural when provided', () => {
    expect(pluralize(3, 'entry', 'entries')).toBe('entries');
    expect(pluralize(1, 'entry', 'entries')).toBe('entry');
  });
});

describe('getAgentCli', () => {
  it.each([
    { name: 'defaults to claude when unset', cfg: {}, expected: 'claude' },
    { name: 'defaults to claude without a config', cfg: null, expected: 'claude' },
    { name: 'honours copilot', cfg: { agent_cli: 'copilot' as const }, expected: 'copilot' },
    { name: 'treats an unknown value as claude', cfg: { agent_cli: 'cursor' as never }, expected: 'claude' },
  ])('$name', ({ cfg, expected }) => {
    expect(getAgentCli(cfg)).toBe(expected);
  });
});

describe('buildClaudeModelOptions', () => {
  it('offers the CLI default first and the known aliases', () => {
    expect(buildClaudeModelOptions('default').map((m) => m.id)).toEqual(['default', 'opus', 'sonnet', 'haiku']);
  });

  it('keeps a hand-edited model id selectable', () => {
    expect(buildClaudeModelOptions('claude-custom-9')).toContainEqual({ id: 'claude-custom-9', name: 'claude-custom-9' });
  });
});

describe('buildCopilotModelOptions', () => {
  const offered = [
    { id: 'auto', name: 'Auto' },
    { id: 'claude-opus-5', name: 'Claude Opus 5' },
  ];

  it.each([
    { name: 'returns nothing when discovery produced no models', models: [], current: 'auto', expected: [] },
    { name: 'renders the offered models untouched', models: offered, current: 'auto', expected: offered },
    { name: 'does not invent an auto entry the backend omitted', models: [{ id: 'gpt-5.6-sol', name: 'GPT-5.6 Sol' }], current: 'gpt-5.6-sol', expected: [{ id: 'gpt-5.6-sol', name: 'GPT-5.6 Sol' }] },
    {
      name: 'appends a saved model that is no longer offered, flagged as unavailable',
      models: offered,
      current: 'claude-opus-4.6',
      expected: [...offered, { id: 'claude-opus-4.6', name: 'claude-opus-4.6 (unavailable)' }],
    },
  ])('$name', ({ models, current, expected }) => {
    expect(buildCopilotModelOptions(models, current)).toEqual(expected);
  });
});

describe('isCopilotModelStale', () => {
  const models = [
    { id: 'auto', name: 'Auto' },
    { id: 'claude-opus-5', name: 'Claude Opus 5' },
  ];

  it.each([
    { name: 'is false when the models could not be loaded', response: null, current: 'auto', expected: false },
    { name: 'is false when the backend did not correct anything', response: { models, configured: 'auto', resolved: 'auto', corrected: false, source: 'cli' }, current: 'auto', expected: false },
    { name: 'is false when the corrected model is still offered', response: { models, configured: 'claude-opus-5', resolved: 'claude-opus-5', corrected: true, source: 'cli' }, current: 'claude-opus-5', expected: false },
    { name: 'is true when the saved model is retired', response: { models, configured: 'claude-opus-4.6', resolved: 'claude-opus-5', corrected: true, source: 'cli' }, current: 'claude-opus-4.6', expected: true },
  ])('$name', ({ response, current, expected }) => {
    expect(isCopilotModelStale(response, current)).toBe(expected);
  });
});

describe('getCopilotSourceNotice', () => {
  it.each([
    { name: 'stays silent for the live CLI catalogue', source: 'cli', expected: null },
    { name: 'stays silent when the source is missing', source: undefined, expected: null },
    { name: 'explains an expired cache', source: 'stale', expected: 'The Copilot CLI is not responding — showing your last known model list, which may be out of date.' },
    { name: 'explains the built-in list', source: 'fallback', expected: 'Could not read the model list from the Copilot CLI — showing a built-in list.' },
    { name: 'falls back to a generic warning for an unknown source', source: 'future-source', expected: 'This model list did not come from the Copilot CLI and may be out of date.' },
  ])('$name', ({ source, expected }) => {
    expect(getCopilotSourceNotice(source)).toBe(expected);
  });
});
