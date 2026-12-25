import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { RepoLabelEditor } from './RepoLabelEditor';
import { RepoLabelsProvider } from '../context/RepoLabelsContext';
import { AppearanceProvider } from '../context/AppearanceContext';

const apiMock = vi.hoisted(() => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  getRepoLabels: vi.fn(),
  updateRepoLabel: vi.fn(),
  suggestRepoLabel: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn(), info: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));

const REPO = 'r1';
const FIELD = 'Your label';
const SAVE = 'Save';
const STATE = 'The Still';

function renderEditor() {
  return render(
    <AppearanceProvider>
      <RepoLabelsProvider>
        <RepoLabelEditor repoId={REPO} repoName="arcanum" stateTitle={STATE} />
      </RepoLabelsProvider>
    </AppearanceProvider>,
  );
}

describe('RepoLabelEditor', () => {
  beforeEach(() => {
    localStorage.clear();
    apiMock.getConfig.mockReset().mockResolvedValue({});
    apiMock.updateConfig.mockReset().mockResolvedValue(undefined);
    apiMock.getRepoLabels.mockReset().mockResolvedValue({});
    apiMock.updateRepoLabel.mockReset();
    apiMock.suggestRepoLabel.mockReset();
    toastMock.error.mockReset();
  });

  it('shows the state title as the label in effect when nothing is stored', async () => {
    renderEditor();
    expect(await screen.findByText(STATE)).toBeInTheDocument();
    expect(screen.getByText(/from the state title/)).toBeInTheDocument();
    expect(screen.getByText('No AI suggestion yet')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: SAVE })).toBeDisabled();
  });

  it('saves a typed label and reports it as the one in effect', async () => {
    apiMock.updateRepoLabel.mockResolvedValue({ custom: 'the watcher', suggested: '' });
    const user = userEvent.setup();
    renderEditor();
    await user.type(screen.getByLabelText(FIELD), 'the watcher');
    await user.click(screen.getByRole('button', { name: SAVE }));
    await waitFor(() => expect(apiMock.updateRepoLabel).toHaveBeenCalledWith(REPO, { custom: 'the watcher' }));
    expect(await screen.findByText(/from your label/)).toBeInTheDocument();
  });

  it('clears a stored label', async () => {
    apiMock.getRepoLabels.mockResolvedValue({ [REPO]: { custom: 'the watcher', suggested: '' } });
    apiMock.updateRepoLabel.mockResolvedValue({ custom: '', suggested: '' });
    const user = userEvent.setup();
    renderEditor();
    await user.click(await screen.findByRole('button', { name: 'Clear your label' }));
    await waitFor(() => expect(apiMock.updateRepoLabel).toHaveBeenCalledWith(REPO, { custom: '' }));
    await waitFor(() => expect(screen.getByLabelText(FIELD)).toHaveValue(''));
  });

  it('asks for a suggestion, then offers to suggest again or clear it', async () => {
    apiMock.suggestRepoLabel.mockResolvedValue({ custom: '', suggested: 'the builder' });
    apiMock.updateRepoLabel.mockResolvedValue({ custom: '', suggested: '' });
    const user = userEvent.setup();
    renderEditor();
    await user.click(screen.getByRole('button', { name: 'Suggest' }));
    expect(await screen.findByRole('button', { name: 'Suggest again' })).toBeInTheDocument();
    expect(screen.getByText(/from the AI suggestion/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Clear the AI suggestion' }));
    await waitFor(() => expect(apiMock.updateRepoLabel).toHaveBeenCalledWith(REPO, { suggested: '' }));
    expect(await screen.findByText('No AI suggestion yet')).toBeInTheDocument();
  });

  it.each<[string, () => void, string, string]>([
    ['a failed suggestion', () => apiMock.suggestRepoLabel.mockRejectedValue(new Error('cli missing')), 'Suggest', 'No suggestion for arcanum: cli missing'],
    ['a failed save', () => apiMock.updateRepoLabel.mockRejectedValue('boom'), SAVE, 'Could not save the label for arcanum: Unknown error'],
  ])('reports %s', async (_name, arrange, button, message) => {
    arrange();
    const user = userEvent.setup();
    renderEditor();
    await user.type(screen.getByLabelText(FIELD), 'x');
    await user.click(screen.getByRole('button', { name: button }));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(message));
  });

  it('says so when every source is off', async () => {
    apiMock.getConfig.mockResolvedValue({ appearance: { label_custom: false, label_ai: false, label_state: false } });
    renderEditor();
    expect(await screen.findByText('The card shows no label.')).toBeInTheDocument();
  });
});
