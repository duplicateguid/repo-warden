import { beforeEach, describe, expect, it } from 'vitest';
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { baseConfig, copilotModelsResponse, findCopilotModelSelect, renderSettings, setupMocks } from './settingsFixture';
import { apiMock } from './settingsMocks';

describe('SettingsContent — AI CLI selector', () => {
  const claudeConfig = { ...baseConfig, agent_cli: 'claude' as const };

  beforeEach(() => {
    setupMocks(claudeConfig);
  });

  it('defaults to Claude, offers its models, and never probes the Copilot CLI', async () => {
    renderSettings();

    const cli = await screen.findByLabelText('AI CLI');
    await waitFor(() => expect(cli).toHaveValue('claude'));
    expect(within(cli).getAllByRole('option').map((o) => o.textContent)).toEqual(['Claude', 'GitHub Copilot']);
    expect(screen.getByLabelText('Claude Model')).toHaveValue('default');
    expect(screen.queryByLabelText('Copilot Model')).not.toBeInTheDocument();
    expect(apiMock.getCopilotModels).not.toHaveBeenCalled();
  });

  it('persists the chosen Claude model', async () => {
    const user = userEvent.setup();
    renderSettings();

    const model = await screen.findByLabelText('Claude Model');
    await user.selectOptions(model, 'opus');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ claude: { model: 'opus' } }));
    await waitFor(() => expect(screen.getByLabelText('Claude Model')).toHaveValue('opus'));
  });

  it('switches to Copilot and swaps in its model field', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.selectOptions(await screen.findByLabelText('AI CLI'), 'copilot');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ agent_cli: 'copilot' }));
    expect(await screen.findByLabelText('Copilot Model')).toBeInTheDocument();
    expect(screen.queryByLabelText('Claude Model')).not.toBeInTheDocument();
    await waitFor(() => expect(apiMock.getCopilotModels).toHaveBeenCalled());
  });

  it('switches back to Claude from Copilot', async () => {
    setupMocks();
    const user = userEvent.setup();
    renderSettings();

    await screen.findByLabelText('Copilot Model');
    await user.selectOptions(screen.getByLabelText('AI CLI'), 'claude');

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ agent_cli: 'claude' }));
    expect(await screen.findByLabelText('Claude Model')).toBeInTheDocument();
  });
});

describe('SettingsContent — optional cluster settings', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('hides the cluster poll interval while the clusters aspect is disabled', async () => {
    renderSettings();

    await screen.findByLabelText('AI CLI');
    expect(screen.queryByLabelText('Cluster Poll Interval')).not.toBeInTheDocument();
  });

  it('shows and saves the cluster poll interval once the aspect is enabled', async () => {
    renderSettings({ clustersEnabled: true });

    const slider = await screen.findByLabelText('Cluster Poll Interval');
    fireEvent.change(slider, { target: { value: '600' } });

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ cluster_poll_interval: 600 }));
  });
});

describe('SettingsContent — Copilot model selector', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('renders the fetched models and persists the chosen one', async () => {
    const user = userEvent.setup();
    renderSettings();

    const select = await findCopilotModelSelect();
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual([
      'Auto',
      'Claude Sonnet 5',
      'Claude Opus 5',
    ]);
    expect(screen.getByText(/Fix CVEs/)).toBeInTheDocument();

    await user.selectOptions(select, 'claude-sonnet-5');

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'claude-sonnet-5' } });
    });
  });

  it('falls back to a text input when the model list cannot be fetched', async () => {
    apiMock.getCopilotModels.mockRejectedValue(new Error('copilot cli missing'));
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'gpt-5.6-sol' } });
    });
  });

  it('falls back to a text input when the model list is empty and defaults a blank entry to the default model', async () => {
    apiMock.getCopilotModels.mockResolvedValue({ models: [], configured: 'claude-opus-5', resolved: 'claude-opus-5', corrected: false, source: 'fallback' });
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'claude-opus-5' } });
    });
  });

  it('warns that a retired saved model was auto-corrected', async () => {
    setupMocks({ ...baseConfig, copilot: { model: 'claude-opus-4.6' } });
    apiMock.getCopilotModels.mockResolvedValue({
      models: [{ id: 'auto', name: 'Auto' }, { id: 'claude-opus-5', name: 'Claude Opus 5' }],
      configured: 'claude-opus-4.6',
      resolved: 'claude-opus-5',
      corrected: true,
      source: 'cli',
    });
    renderSettings();

    const select = await screen.findByLabelText('Copilot Model');
    await waitFor(() => expect((select as HTMLSelectElement).value).toBe('claude-opus-4.6'));
    expect(
      await screen.findByText('claude-opus-4.6 is no longer available — claude-opus-5 will be used instead.'),
    ).toBeInTheDocument();
  });

  it.each([
    {
      name: 'shows no source notice for a live CLI catalogue',
      source: 'cli',
      notice: null,
    },
    {
      name: 'warns that the model list is served from an expired cache',
      source: 'stale',
      notice: 'The Copilot CLI is not responding — showing your last known model list, which may be out of date.',
    },
    {
      name: 'hints when the model list did not come from the Copilot CLI',
      source: 'fallback',
      notice: 'Could not read the model list from the Copilot CLI — showing a built-in list.',
    },
    {
      name: 'warns generically for an unknown source',
      source: 'something-new',
      notice: 'This model list did not come from the Copilot CLI and may be out of date.',
    },
  ])('$name', async ({ source, notice }) => {
    apiMock.getCopilotModels.mockResolvedValue({
      models: [{ id: 'auto', name: 'Auto' }, { id: 'claude-opus-5', name: 'Claude Opus 5' }],
      configured: 'auto',
      resolved: 'auto',
      corrected: false,
      source,
    });
    renderSettings();

    await screen.findByLabelText('Copilot Model');

    if (notice) {
      expect(await screen.findByText(notice)).toBeInTheDocument();
    } else {
      expect(screen.queryByText(/Copilot CLI is not responding|showing a built-in list|may be out of date/)).not.toBeInTheDocument();
    }
  });
});

describe('SettingsContent — Copilot model free-text normalization', () => {
  beforeEach(() => {
    setupMocks();
    apiMock.getCopilotModels.mockRejectedValue(new Error('copilot cli missing'));
  });

  function mockNormalizedSave(persisted: string) {
    apiMock.updateConfig.mockImplementation((patch: Record<string, unknown>) =>
      Promise.resolve({ ...baseConfig, ...patch, copilot: { model: persisted } }),
    );
  }

  it.each([
    { name: 'adopts the default when the field is left blank', typed: '', persisted: 'claude-opus-5', expectedSent: 'claude-opus-5' },
    { name: 'adopts the model the backend substituted for an unknown id', typed: 'made-up-model', persisted: 'claude-opus-5', expectedSent: 'made-up-model' },
    { name: 'leaves a valid model untouched', typed: 'gpt-5.6-sol', persisted: 'gpt-5.6-sol', expectedSent: 'gpt-5.6-sol' },
    { name: 'trims surrounding whitespace before saving and adopts the stored value', typed: '  gpt-5.6-sol  ', persisted: 'gpt-5.6-sol', expectedSent: 'gpt-5.6-sol' },
  ])('$name', async ({ typed, persisted, expectedSent }) => {
    mockNormalizedSave(persisted);
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    expect(input.tagName).toBe('INPUT');

    await user.clear(input);
    if (typed) await user.type(input, typed);
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: expectedSent } });
    });
    await waitFor(() => {
      expect((input as HTMLInputElement).value).toBe(persisted);
    });
  });

  it('keeps the typed value when the save fails', async () => {
    apiMock.updateConfig.mockRejectedValue(new Error('disk full'));
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');
    await user.tab();

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ copilot: { model: 'gpt-5.6-sol' } });
    });
    expect((input as HTMLInputElement).value).toBe('gpt-5.6-sol');
  });

  it('does not clobber a value typed while the save is still in flight', async () => {
    let resolveSave: (cfg: Record<string, unknown>) => void = () => {};
    apiMock.updateConfig.mockImplementation(
      () => new Promise<Record<string, unknown>>((resolve) => { resolveSave = resolve; }),
    );
    const user = userEvent.setup();
    renderSettings();

    const input = await screen.findByLabelText('Copilot Model');
    await user.clear(input);
    await user.type(input, 'made-up-model');
    await user.tab();

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalled());

    await user.clear(input);
    await user.type(input, 'gpt-5.6-sol');

    resolveSave({ ...baseConfig, copilot: { model: 'claude-opus-5' } });

    await waitFor(() => {
      expect((input as HTMLInputElement).value).toBe('gpt-5.6-sol');
    });
  });

  it('adopts the persisted model chosen from the select', async () => {
    apiMock.getCopilotModels.mockResolvedValue(copilotModelsResponse);
    mockNormalizedSave('claude-opus-5');
    const user = userEvent.setup();
    renderSettings();

    const select = await findCopilotModelSelect();
    await user.selectOptions(select, 'claude-sonnet-5');

    await waitFor(() => {
      expect((select as HTMLSelectElement).value).toBe('claude-opus-5');
    });
  });
});

describe('SettingsContent — automatic worktree clean-up', () => {
  it('is off unless configured, warns about ignored files and saves the toggle', async () => {
    setupMocks();
    const user = userEvent.setup();
    renderSettings();

    const toggle = await screen.findByRole('switch', { name: 'Remove stale worktrees automatically' });
    expect(toggle).not.toBeChecked();
    expect(screen.getByText(/takes its git-ignored files/)).toBeInTheDocument();
    await user.click(toggle);
    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ worktree_auto_prune: true }));
    await waitFor(() => expect(toggle).toBeChecked());
  });
});

describe('SettingsContent — daily security scan', () => {
  it.each([
    { saved: true, next: false },
    { saved: false, next: true },
  ])('shows daily_scan $saved and saves $next when flipped', async ({ saved, next }) => {
    setupMocks({ ...baseConfig, daily_scan: saved });
    const user = userEvent.setup();
    renderSettings();

    const toggle = await screen.findByRole('switch', { name: 'Daily security scan' });
    expect(toggle).toHaveAttribute('aria-checked', String(saved));
    await user.click(toggle);

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ daily_scan: next }));
    await waitFor(() => expect(toggle).toHaveAttribute('aria-checked', String(next)));
  });
});

describe('SettingsContent — assisted rebase', () => {
  it.each([
    { saved: false, shown: false },
    { saved: true, shown: true },
  ])('shows assisted_rebase $saved and saves the opposite when flipped', async ({ saved, shown }) => {
    setupMocks({ ...baseConfig, assisted_rebase: saved === true });
    const user = userEvent.setup();
    renderSettings();

    const toggle = await screen.findByRole('switch', { name: 'Assisted rebase' });
    expect(toggle).toHaveAttribute('aria-checked', String(shown));
    await user.click(toggle);

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ assisted_rebase: !shown }));
    await waitFor(() => expect(toggle).toHaveAttribute('aria-checked', String(!shown)));
  });
});

describe('SettingsContent — editor setting', () => {
  const EDITOR_LABEL = 'Editor';

  it.each([
    { name: 'saves a typed command', saved: '', typed: 'zed --wait' },
    { name: 'clears the command', saved: 'code', typed: '' },
  ])('$name', async ({ saved, typed }) => {
    setupMocks({ ...baseConfig, editor: saved });
    renderSettings();

    const field = await screen.findByLabelText(EDITOR_LABEL);
    await waitFor(() => expect(field).toHaveValue(saved));
    // Let the loaded value pass the save debounce, as it has before anyone types.
    await act(() => new Promise((resolve) => setTimeout(resolve, 900)));
    fireEvent.change(field, { target: { value: typed } });

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith({ editor: typed }), { timeout: 2000 });
  });

  it('names the fallback', async () => {
    setupMocks();
    renderSettings();

    expect(await screen.findByText(/The command used by Open in editor/)).toHaveTextContent(
      'Leave empty to use $VISUAL, then $EDITOR; under the background service these are the values saved by arc daemon install.',
    );
  });
});
