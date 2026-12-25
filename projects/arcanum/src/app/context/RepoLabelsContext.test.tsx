import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, render, screen, waitFor } from '@testing-library/react';
import { RepoLabelsProvider, useRepoLabels, type RepoLabels } from './RepoLabelsContext';

const apiMock = vi.hoisted(() => ({
  getRepoLabels: vi.fn(),
  updateRepoLabel: vi.fn(),
  suggestRepoLabel: vi.fn(),
}));

vi.mock('../api/client', () => ({ api: apiMock }));

const REPO = 'r1';
let ctx: RepoLabels;

function Probe() {
  ctx = useRepoLabels();
  return (
    <>
      <span data-testid="custom">{ctx.labels[REPO]?.custom ?? ''}</span>
      <span data-testid="suggested">{ctx.labels[REPO]?.suggested ?? ''}</span>
      <span data-testid="busy">{String(ctx.suggesting.has(REPO))}</span>
    </>
  );
}

function renderProvider() {
  return render(<RepoLabelsProvider><Probe /></RepoLabelsProvider>);
}

describe('RepoLabelsProvider', () => {
  beforeEach(() => {
    apiMock.getRepoLabels.mockReset().mockResolvedValue({ [REPO]: { custom: 'the watcher', suggested: '' } });
    apiMock.updateRepoLabel.mockReset();
    apiMock.suggestRepoLabel.mockReset();
  });

  it('loads the stored labels', async () => {
    renderProvider();
    await waitFor(() => expect(screen.getByTestId('custom')).toHaveTextContent('the watcher'));
  });

  it('keeps working with no labels when loading fails', async () => {
    apiMock.getRepoLabels.mockRejectedValue(new Error('down'));
    renderProvider();
    await waitFor(() => expect(apiMock.getRepoLabels).toHaveBeenCalled());
    expect(screen.getByTestId('custom')).toHaveTextContent('');
  });

  it('stores what the server returns for an update', async () => {
    apiMock.updateRepoLabel.mockResolvedValue({ custom: 'the keeper', suggested: '' });
    renderProvider();
    await act(async () => { await ctx.update(REPO, { custom: 'the keeper' }); });
    expect(apiMock.updateRepoLabel).toHaveBeenCalledWith(REPO, { custom: 'the keeper' });
    expect(screen.getByTestId('custom')).toHaveTextContent('the keeper');
  });

  it('marks a repo busy while a suggestion runs and stores the result', async () => {
    let finish: (v: { custom: string; suggested: string }) => void = () => {};
    apiMock.suggestRepoLabel.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
    renderProvider();
    let pending: Promise<unknown> = Promise.resolve();
    act(() => { pending = ctx.suggest(REPO); });
    await waitFor(() => expect(screen.getByTestId('busy')).toHaveTextContent('true'));
    await act(async () => { finish({ custom: '', suggested: 'the builder' }); await pending; });
    expect(screen.getByTestId('busy')).toHaveTextContent('false');
    expect(screen.getByTestId('suggested')).toHaveTextContent('the builder');
  });

  it('clears the busy mark and rejects when a suggestion fails', async () => {
    apiMock.suggestRepoLabel.mockRejectedValue(new Error('no cli'));
    renderProvider();
    let caught = '';
    await act(async () => { await ctx.suggest(REPO).catch((e: Error) => { caught = e.message; }); });
    expect(caught).toBe('no cli');
    expect(screen.getByTestId('busy')).toHaveTextContent('false');
  });
});

describe('useRepoLabels without a provider', () => {
  it('returns an empty, inert set of labels', async () => {
    render(<Probe />);
    expect(ctx.labels).toEqual({});
    await expect(ctx.update(REPO, { custom: 'x' })).resolves.toEqual({ custom: '', suggested: '' });
    await expect(ctx.suggest(REPO)).resolves.toEqual({ custom: '', suggested: '' });
  });
});
