import type React from 'react';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AmendDialog } from './AmendDialog';
import type { Repository } from './RepoCard';

const apiMock = vi.hoisted(() => ({
  getLastCommit: vi.fn(),
  amendRepo: vi.fn(),
}));

const toastMock = vi.hoisted(() => ({ error: vi.fn() }));

vi.mock('sonner', () => ({ toast: toastMock }));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('@loom/ui/dialog', () => ({
  Dialog: ({ open, children }: { open: boolean; children: React.ReactNode }) => (open ? <div role="dialog">{children}</div> : null),
  DialogContent: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogHeader: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
  DialogTitle: ({ children, ...props }: React.HTMLAttributes<HTMLHeadingElement>) => <h2 {...props}>{children}</h2>,
  DialogFooter: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
}));

function makeRepo(overrides: Partial<Repository> = {}): Repository {
  return {
    id: 'repo-1',
    name: 'arcanum',
    path: '/repos/arcanum',
    branch: 'feature/amend',
    status: 'ahead',
    lastCommit: 'abc123',
    lastPull: 'just now',
    ahead: 2,
    behind: 0,
    uncommittedChanges: 3,
    isGitHub: true,
    hasGolem: false,
    remoteUrl: 'git@github.com:owner/arcanum.git',
    remoteProtocol: 'ssh',
    worktrees: [],
    ...overrides,
  };
}

function renderDialog(overrides: Partial<React.ComponentProps<typeof AmendDialog>> = {}) {
  const props = {
    open: true,
    onOpenChange: vi.fn(),
    repo: makeRepo(),
    onSuccess: vi.fn(),
    ...overrides,
  };

  const result = render(<AmendDialog {...props} />);
  return { ...result, props };
}

describe('AmendDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    apiMock.getLastCommit.mockResolvedValue({ message: 'Original commit message' });
    apiMock.amendRepo.mockResolvedValue({ lastCommitMessage: 'Original commit message', pushed: true });
  });

  it('renders nothing and does not fetch when closed or missing a repository', () => {
    const closed = renderDialog({ open: false });
    expect(closed.container).toBeEmptyDOMElement();
    expect(apiMock.getLastCommit).not.toHaveBeenCalled();

    const missingRepo = renderDialog({ repo: null });
    expect(missingRepo.container).toBeEmptyDOMElement();
    expect(apiMock.getLastCommit).not.toHaveBeenCalled();
  });

  it('loads the last commit message when opened and shows repository context', async () => {
    let resolveCommit!: (value: { message: string }) => void;
    apiMock.getLastCommit.mockReturnValue(new Promise((resolve) => {
      resolveCommit = resolve;
    }));

    renderDialog();

    expect(screen.getByRole('dialog')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: /Amend & Push — arcanum/i })).toBeInTheDocument();
    expect(screen.getByText(/Branch:/i)).toBeInTheDocument();
    expect(screen.getByText('feature/amend')).toBeInTheDocument();
    expect(screen.getByText('3 uncommitted changes')).toBeInTheDocument();
    expect(screen.getByText(/2 ahead/i)).toBeInTheDocument();
    expect(screen.getByText('Loading...')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Amend & Push' })).toBeDisabled();

    resolveCommit({ message: 'Loaded commit message' });

    const textarea = await screen.findByRole('textbox');
    expect(textarea).toHaveValue('Loaded commit message');
    expect(screen.getByRole('button', { name: 'Amend & Push' })).toBeEnabled();
    expect(apiMock.getLastCommit).toHaveBeenCalledWith('repo-1');
  });

  it('recovers from last commit loading failures', async () => {
    apiMock.getLastCommit.mockRejectedValue(new Error('git log failed'));

    renderDialog({ repo: makeRepo({ ahead: 0, uncommittedChanges: 0 }) });

    expect(screen.getByText('Loading...')).toBeInTheDocument();
    const textarea = await screen.findByRole('textbox');
    expect(textarea).toHaveValue('');
    expect(screen.queryByText(/uncommitted changes/i)).not.toBeInTheDocument();
    expect(screen.queryByText(/ahead/i)).not.toBeInTheDocument();
  });

  it('submits an edited message, closes, and reports success', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const onSuccess = vi.fn();

    renderDialog({ onOpenChange, onSuccess });

    const textarea = await screen.findByRole('textbox');
    await user.clear(textarea);
    await user.type(textarea, 'New amended message');
    await user.click(screen.getByRole('button', { name: 'Amend & Push' }));

    await waitFor(() => expect(apiMock.amendRepo).toHaveBeenCalledWith('repo-1', {
      push: true,
      message: 'New amended message',
    }));
    expect(onOpenChange).toHaveBeenCalledWith(false);
    expect(onSuccess).toHaveBeenCalledTimes(1);
  });

  it('can disable pushing and keeps the original message unchanged', async () => {
    const user = userEvent.setup();

    renderDialog();

    await screen.findByDisplayValue('Original commit message');
    await user.click(screen.getByRole('button', { name: 'Enabled' }));

    expect(screen.getByRole('button', { name: 'Disabled' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Amend' }));

    await waitFor(() => expect(apiMock.amendRepo).toHaveBeenCalledWith('repo-1', {
      push: false,
      message: '',
    }));
  });

  it('keeps the dialog open when amending fails, says why, and clears loading state', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const onSuccess = vi.fn();
    apiMock.amendRepo.mockRejectedValue(new Error('already syncing'));

    renderDialog({ onOpenChange, onSuccess });

    await screen.findByDisplayValue('Original commit message');
    await user.click(screen.getByRole('button', { name: 'Amend & Push' }));

    await waitFor(() => expect(apiMock.amendRepo).toHaveBeenCalledWith('repo-1', {
      push: true,
      message: '',
    }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'Amend & Push' })).toBeEnabled());
    expect(toastMock.error).toHaveBeenCalledWith('Failed to amend arcanum: already syncing', { duration: Infinity });
    expect(onOpenChange).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it('invokes the close callback when canceled', async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();

    renderDialog({ onOpenChange });

    await screen.findByRole('textbox');
    await user.click(screen.getByRole('button', { name: 'Cancel' }));

    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});
