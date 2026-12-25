import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { CardLabelSettings } from './CardLabelSettings';
import { RepoLabelsProvider } from '../context/RepoLabelsContext';
import { AppearanceProvider } from '../context/AppearanceContext';

const apiMock = vi.hoisted(() => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  getRepoLabels: vi.fn(),
  updateRepoLabel: vi.fn(),
  suggestRepoLabel: vi.fn(),
  listRepos: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), info: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));

const BULK = 'Suggest missing labels';
const AI_SWITCH = 'Use ai suggestion for card labels';

function renderSettings() {
  return render(
    <AppearanceProvider>
      <RepoLabelsProvider>
        <CardLabelSettings />
      </RepoLabelsProvider>
    </AppearanceProvider>,
  );
}

describe('CardLabelSettings', () => {
  beforeEach(() => {
    localStorage.clear();
    apiMock.getConfig.mockReset().mockResolvedValue({});
    apiMock.updateConfig.mockReset().mockResolvedValue(undefined);
    apiMock.getRepoLabels.mockReset().mockResolvedValue({ a: { custom: '', suggested: 'the builder' } });
    apiMock.suggestRepoLabel.mockReset().mockResolvedValue({ custom: '', suggested: 'the scribe' });
    apiMock.listRepos.mockReset().mockResolvedValue([{ id: 'a' }, { id: 'b' }, { id: 'c' }]);
    Object.values(toastMock).forEach((m) => m.mockReset());
  });

  it('lists the three sources in chain order, all on by default', () => {
    renderSettings();
    const switches = screen.getAllByRole('switch');
    expect(switches.map((s) => s.getAttribute('aria-label'))).toEqual([
      'Use your own label for card labels',
      AI_SWITCH,
      'Use state title for card labels',
    ]);
    switches.forEach((s) => expect(s).toBeChecked());
  });

  it('saves a switched-off source and hides the bulk button with AI off', async () => {
    const user = userEvent.setup();
    renderSettings();
    await user.click(screen.getByLabelText(AI_SWITCH));
    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith(
      expect.objectContaining({ appearance: expect.objectContaining({ label_ai: false, label_custom: true, label_state: true }) }),
    ));
    expect(screen.queryByRole('button', { name: BULK })).not.toBeInTheDocument();
  });

  it('asks only for repos without a suggestion, one after another', async () => {
    const user = userEvent.setup();
    renderSettings();
    await waitFor(() => expect(apiMock.getRepoLabels).toHaveBeenCalled());
    await user.click(await screen.findByRole('button', { name: BULK }));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Suggested labels for 2 repositories.'));
    expect(apiMock.suggestRepoLabel.mock.calls.map((c) => c[0])).toEqual(['b', 'c']);
    expect(screen.getByRole('button', { name: BULK })).toBeEnabled();
  });

  it('reports how many suggestions failed', async () => {
    apiMock.suggestRepoLabel.mockRejectedValueOnce(new Error('timeout'));
    const user = userEvent.setup();
    renderSettings();
    await waitFor(() => expect(apiMock.getRepoLabels).toHaveBeenCalled());
    await user.click(await screen.findByRole('button', { name: BULK }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('1 of 2 suggestions failed: timeout'));
  });

  it('says so when nothing is missing', async () => {
    apiMock.listRepos.mockResolvedValue([{ id: 'a' }]);
    const user = userEvent.setup();
    renderSettings();
    await screen.findByRole('button', { name: BULK });
    await waitFor(() => expect(apiMock.getRepoLabels).toHaveBeenCalled());
    await user.click(screen.getByRole('button', { name: BULK }));
    await waitFor(() => expect(toastMock.info).toHaveBeenCalled());
    expect(apiMock.suggestRepoLabel).not.toHaveBeenCalled();
  });

  it('reports a failure to list repositories', async () => {
    apiMock.listRepos.mockRejectedValue(new Error('offline'));
    const user = userEvent.setup();
    renderSettings();
    await user.click(screen.getByRole('button', { name: BULK }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Could not list repositories: offline'));
  });
});
