import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import {
  CantripPaletteProvider,
  cardRepoId,
  describeCantripFailure,
  isPaletteShortcut,
  shortcutTarget,
  type PaletteRepo,
} from './CantripPaletteContext';
import { CantripMenu } from '../components/CantripMenu';
import { stepIndex } from '../components/CantripPalette';
import type { Cantrip } from '../api/client';

const { apiMock, confirmMock, toastMock } = vi.hoisted(() => ({
  apiMock: {
    checkCantripAvailability: vi.fn(),
    runCantrip: vi.fn(),
    deleteRepo: vi.fn(),
  },
  confirmMock: vi.fn(),
  toastMock: {
    error: vi.fn(),
    success: vi.fn(),
  },
}));

const refreshJobsMock = vi.hoisted(() => vi.fn());
vi.mock('../components/jobs/jobStore', () => ({ refreshJobs: refreshJobsMock }));
vi.mock('../api/client', () => ({
  api: apiMock,
}));

vi.mock('@loom/ui/confirm-dialog', () => ({
  useConfirmDialog: () => [<div data-testid="confirm-dialog" key="confirm-dialog" />, confirmMock],
}));

vi.mock('sonner', () => ({
  toast: toastMock,
}));

const repoProps = {
  repoId: 'repo-1',
  repoPath: '/workspace/acme',
  repoName: 'acme',
};

function cantrip(overrides: Partial<Cantrip> = {}): Cantrip {
  return {
    description: 'Run tests',
    run: 'task test {repo} {repo.name}',
    scope: 'repo',
    output: 'terminal',
    trigger: 'manual',
    ...overrides,
  };
}

const OTHER_REPO: PaletteRepo = { id: 'repo-2', name: 'beta', path: '/workspace/beta' };
const SEARCH_CANTRIPS = 'Search cantrips';
const SEARCH_REPOS = 'Search repositories';
const CTRL_K = '{Control>}k{/Control}';

interface RenderOptions {
  cantrips?: Record<string, Cantrip>;
  ecosystems?: string[];
  onRunInTerminal?: (repoId: string, command: string) => void;
  onRunFleet?: (command: string) => void;
  onRepoDeleted?: () => void;
  path?: string;
}

/** The provider around one repo card, as the app mounts it. */
function renderMenu({
  cantrips = { test: cantrip() },
  ecosystems = ['node'],
  onRunInTerminal = vi.fn(),
  onRunFleet = vi.fn(),
  onRepoDeleted = vi.fn(),
  path = '/',
}: RenderOptions = {}) {
  const repos: PaletteRepo[] = [
    { id: repoProps.repoId, name: repoProps.repoName, path: repoProps.repoPath, ecosystems },
    OTHER_REPO,
  ];
  return render(
    <MemoryRouter initialEntries={[path]}>
      <CantripPaletteProvider
        repos={repos}
        cantrips={cantrips}
        onRunInTerminal={onRunInTerminal}
        onRunFleet={onRunFleet}
        onRepoDeleted={onRepoDeleted}
      >
        <div data-repo-card={repoProps.repoId}>
          <CantripMenu repoId={repoProps.repoId} repoName={repoProps.repoName} />
        </div>
        <p>elsewhere</p>
      </CantripPaletteProvider>
    </MemoryRouter>,
  );
}

async function openMenu() {
  await userEvent.click(screen.getByTitle('Cantrips (Ctrl+K)'));
}

describe('CantripMenu', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiMock.checkCantripAvailability.mockResolvedValue({ availability: {} });
    apiMock.runCantrip.mockResolvedValue({ results: [] });
    apiMock.deleteRepo.mockResolvedValue({ deleted: repoProps.repoId });
    confirmMock.mockResolvedValue(true);
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      callback(0);
      return 1;
    });
  });

  it('renders the trigger and opens grouped manual cantrips without probing when no conditions exist', async () => {
    renderMenu({
      cantrips: {
        test: cantrip({ description: 'Test project', group: 'Quality', ecosystem: 'node' }),
        build: cantrip({ description: 'Build project', group: 'Quality' }),
        fleet: cantrip({ description: 'Fleet only', scope: 'all' }),
        otherEco: cantrip({ description: 'Ruby task', ecosystem: 'ruby' }),
        automatic: cantrip({ description: 'Automatic task', trigger: 'auto' }),
      },
    });

    expect(screen.getByTitle('Cantrips (Ctrl+K)')).toBeInTheDocument();

    await openMenu();

    expect(apiMock.checkCantripAvailability).not.toHaveBeenCalled();
    expect(screen.getByText('Quality')).toBeInTheDocument();
    expect(screen.getByText('Test project')).toBeInTheDocument();
    expect(screen.getByText('Build project')).toBeInTheDocument();
    expect(screen.queryByText('Fleet only')).not.toBeInTheDocument();
    expect(screen.queryByText('Ruby task')).not.toBeInTheDocument();
    expect(screen.queryByText('Automatic task')).not.toBeInTheDocument();
    expect(screen.getByText('Delete Repository')).toBeInTheDocument();
  });

  it('probes condition-based availability and hides unavailable cantrips', async () => {
    apiMock.checkCantripAvailability.mockResolvedValue({
      availability: { present: true, missing: false },
    });
    renderMenu({
      cantrips: {
        present: cantrip({ description: 'Present action', condition: 'test -f package.json' }),
        missing: cantrip({ description: 'Missing action', condition: 'test -f missing' }),
      },
    });

    await openMenu();

    expect(apiMock.checkCantripAvailability).toHaveBeenCalledWith(repoProps.repoPath);
    await waitFor(() => expect(screen.queryByText('Missing action')).not.toBeInTheDocument());
    expect(screen.getByText('Present action')).toBeInTheDocument();
  });

  it('falls back to showing condition cantrips when availability probing fails', async () => {
    apiMock.checkCantripAvailability.mockRejectedValue(new Error('probe failed'));
    renderMenu({
      cantrips: {
        guarded: cantrip({ description: 'Guarded action', condition: 'test -f file' }),
      },
    });

    await openMenu();

    await waitFor(() => expect(screen.getByText('Guarded action')).toBeInTheDocument());
  });

  it('runs a terminal cantrip with expanded repo template variables', async () => {
    const onRunInTerminal = vi.fn();
    renderMenu({
      onRunInTerminal,
      cantrips: {
        test: cantrip({ description: 'Run terminal', run: 'echo {repo} {repo.name}' }),
      },
    });

    await openMenu();
    await userEvent.click(screen.getByText('Run terminal'));

    await waitFor(() => expect(onRunInTerminal).toHaveBeenCalledWith(repoProps.repoId, 'echo /workspace/acme acme'));
  });

  it('types nothing and reports why when a terminal cantrip is refused', async () => {
    const onRunInTerminal = vi.fn();
    renderMenu({
      onRunInTerminal,
      cantrips: { bad: cantrip({ description: 'Bad quoting', run: `echo '{repo.name}'` }) },
    });

    await openMenu();
    await userEvent.click(screen.getByText('Bad quoting'));

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(
      expect.stringContaining('Failed to run "Bad quoting": {repo.name} is inside quotes'),
    ));
    expect(onRunInTerminal).not.toHaveBeenCalled();
  });

  it('requires confirmation before running destructive cantrips', async () => {
    const onRunInTerminal = vi.fn();
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    renderMenu({
      onRunInTerminal,
      cantrips: {
        clean: cantrip({ description: 'Clean workspace', confirm: true }),
      },
    });

    await openMenu();
    await userEvent.click(screen.getByText('Clean workspace'));
    expect(confirmMock).toHaveBeenCalledWith({
      title: 'Run cantrip',
      description: 'Run "Clean workspace" on acme?',
      confirmLabel: 'Run',
      variant: 'destructive',
    });
    expect(onRunInTerminal).not.toHaveBeenCalled();

    // A declined confirmation leaves the palette open for another try.
    await userEvent.click(screen.getByText('Clean workspace'));
    await waitFor(() => expect(onRunInTerminal).toHaveBeenCalledTimes(1));
  });

  it('runs silent cantrips through the api and reports success or failure', async () => {
    apiMock.runCantrip.mockResolvedValueOnce({ results: [] }).mockRejectedValueOnce(new Error('boom'));
    renderMenu({
      cantrips: {
        silent: cantrip({ description: 'Silent action', output: 'silent' }),
      },
    });

    await openMenu();
    await userEvent.click(screen.getByText('Silent action'));
    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Ran "Silent action"'));
    expect(refreshJobsMock).not.toHaveBeenCalled();
    expect(apiMock.runCantrip).toHaveBeenCalledWith('silent', repoProps.repoPath);

    await openMenu();
    await userEvent.click(screen.getByText('Silent action'));
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith('Failed to run "Silent action": boom'));
  });

  it('says that a silent cantrip has started when it runs as a job', async () => {
    apiMock.runCantrip.mockResolvedValueOnce({ results: [], jobs: [{ id: 'j1', kind: 'cantrip' }] });
    renderMenu({ cantrips: { silent: cantrip({ description: 'Silent action', output: 'silent' }) } });

    await openMenu();
    await userEvent.click(screen.getByText('Silent action'));

    await waitFor(() => expect(toastMock.success).toHaveBeenCalledWith('Started "Silent action". Follow it in the jobs tray.'));
    expect(refreshJobsMock).toHaveBeenCalledOnce();
    expect(toastMock.success).toHaveBeenCalledTimes(1);
  });

  it.each([
    { name: 'a non-zero exit, quoting the first output line', results: [{ name: 'silent', repo: '/r', output: 'wl-copy: not found\nmore', exitCode: 127, duration: 1 }], want: 'wl-copy: not found' },
    { name: 'a launch error', results: [{ name: 'silent', repo: '/r', output: '', exitCode: -1, duration: 1, error: 'context deadline exceeded' }], want: 'context deadline exceeded' },
    { name: 'a silent non-zero exit', results: [{ name: 'silent', repo: '/r', output: '', exitCode: 2, duration: 1 }], want: 'exit code 2' },
    { name: 'a run refused by the job limit', results: [{ name: 'silent', repo: '/r', output: '', exitCode: -1, duration: 0, error: 'too many jobs in the repository: 3' }], want: 'too many jobs in the repository: 3' },
  ])('reports $name instead of success', async ({ results, want }) => {
    apiMock.runCantrip.mockResolvedValueOnce({ results, jobs: [] });
    renderMenu({ cantrips: { silent: cantrip({ description: 'Silent action', output: 'silent' }) } });

    await openMenu();
    await userEvent.click(screen.getByText('Silent action'));

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(`"Silent action" failed: ${want}`));
    expect(toastMock.success).not.toHaveBeenCalled();
  });

  it.each([
    { name: 'no results', results: undefined },
    { name: 'only successful results', results: [{ name: 'a', repo: '/r', output: 'ok', exitCode: 0, duration: 1 }] },
  ])('describeCantripFailure returns null for $name', ({ results }) => {
    expect(describeCantripFailure(results)).toBeNull();
  });

  it('deletes a repository only after confirmation', async () => {
    const onRepoDeleted = vi.fn();
    confirmMock.mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    renderMenu({ onRepoDeleted });

    await openMenu();
    await userEvent.click(screen.getByText('Delete Repository'));
    expect(apiMock.deleteRepo).not.toHaveBeenCalled();

    await userEvent.click(screen.getByText('Delete Repository'));
    await waitFor(() => expect(apiMock.deleteRepo).toHaveBeenCalledWith(repoProps.repoId));
    expect(onRepoDeleted).toHaveBeenCalledTimes(1);
  });

  it('shows why the server refused to delete a repository', async () => {
    const onRepoDeleted = vi.fn();
    apiMock.deleteRepo.mockRejectedValue(new Error('cannot delete'));
    renderMenu({ onRepoDeleted });

    await openMenu();
    await userEvent.click(screen.getByText('Delete Repository'));

    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(
      expect.stringContaining('cannot delete'),
      { duration: Infinity },
    ));
    expect(onRepoDeleted).not.toHaveBeenCalled();
  });

  it('renders an empty menu message when availability filters out every cantrip', async () => {
    apiMock.checkCantripAvailability.mockResolvedValue({ availability: { hidden: false } });
    renderMenu({
      cantrips: {
        hidden: cantrip({ description: 'Hidden action', condition: 'false' }),
      },
    });

    await openMenu();

    await waitFor(() => expect(screen.getByText('No actions available')).toBeInTheDocument());
    expect(screen.queryByText('Hidden action')).not.toBeInTheDocument();
  });

  it('keeps the card button when no cantrip applies, so the repo can still be deleted', async () => {
    renderMenu({
      cantrips: {
        wrongEco: cantrip({ description: 'Go task', ecosystem: 'go' }),
        automatic: cantrip({ description: 'Scheduled', trigger: 'schedule' }),
      },
    });

    await openMenu();

    expect(screen.getByText('No actions available')).toBeInTheDocument();
    expect(screen.queryByText('Scheduled')).not.toBeInTheDocument();
    expect(screen.getByText('Delete Repository')).toBeInTheDocument();
  });
});

describe('CantripMenu palette', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiMock.checkCantripAvailability.mockResolvedValue({
      availability: { pull: true, remote: false },
    });
    apiMock.runCantrip.mockResolvedValue({ results: [] });
    confirmMock.mockResolvedValue(true);
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      callback(0);
      return 1;
    });
  });

  const cantrips = {
    pull: cantrip({ description: 'Pull with rebase', group: 'Git', condition: 'true' }),
    push: cantrip({ description: 'Push branch', group: 'Git' }),
    remote: cantrip({ description: 'Open remote', condition: 'git remote', reason: 'No remote configured' }),
    images: cantrip({ description: 'Build images', ecosystem: 'golem' }),
  };

  it('keeps unrunnable cantrips out of the list and explains them on request', async () => {
    renderMenu({ cantrips });
    await openMenu();

    await waitFor(() => expect(screen.queryByText('Open remote')).not.toBeInTheDocument());
    expect(screen.queryByText('Build images')).not.toBeInTheDocument();
    expect(screen.getByText('2 not available')).toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Show why' }));
    expect(screen.getByText('Open remote')).toBeInTheDocument();
    expect(screen.getByText('No remote configured')).toBeInTheDocument();
    expect(screen.getByText('Not a golem repository')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Open remote/ })).not.toBeInTheDocument();

    await userEvent.click(screen.getByRole('button', { name: 'Hide' }));
    expect(screen.queryByText('No remote configured')).not.toBeInTheDocument();
  });

  it('explains a hidden cantrip when the search matches it', async () => {
    renderMenu({ cantrips });
    await openMenu();
    await waitFor(() => expect(screen.getByText('2 not available')).toBeInTheDocument());

    await userEvent.type(screen.getByLabelText(SEARCH_CANTRIPS), 'remote');

    expect(screen.queryByText('Pull with rebase')).not.toBeInTheDocument();
    expect(screen.getByText('Open remote')).toBeInTheDocument();
    expect(screen.getByText('No remote configured')).toBeInTheDocument();
    expect(screen.queryByText('No cantrips match')).not.toBeInTheDocument();
  });

  it('says so when a search matches nothing', async () => {
    renderMenu({ cantrips });
    await openMenu();
    await userEvent.type(screen.getByLabelText(SEARCH_CANTRIPS), 'zzz');
    expect(screen.getByText('No cantrips match')).toBeInTheDocument();
  });

  it('runs the highlighted cantrip from the keyboard', async () => {
    const onRunInTerminal = vi.fn();
    renderMenu({ cantrips, onRunInTerminal });
    await openMenu();

    const search = screen.getByLabelText(SEARCH_CANTRIPS);
    await userEvent.type(search, '{ArrowDown}{ArrowDown}{ArrowUp}{Enter}');

    await waitFor(() => expect(onRunInTerminal).toHaveBeenCalledTimes(1));
    expect(screen.queryByLabelText(SEARCH_CANTRIPS)).not.toBeInTheDocument();
  });

});

describe('global shortcut and target', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiMock.checkCantripAvailability.mockResolvedValue({ availability: {} });
    apiMock.runCantrip.mockResolvedValue({ results: [] });
    confirmMock.mockResolvedValue(true);
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      callback(0);
      return 1;
    });
  });

  const cantrips = {
    push: cantrip({ description: 'Push branch', group: 'Git' }),
    dirty: cantrip({ description: 'Show dirty repos', scope: 'all' }),
    nuke: cantrip({ description: 'Reset everything', scope: 'all', confirm: true, group: 'Danger' }),
    sweep: cantrip({ description: 'Nightly sweep', scope: 'all', trigger: 'schedule' }),
  };
  const chip = (target: string) => screen.getByRole('button', { name: `Run on: ${target}. Change target` });

  it('opens on the fleet cantrips from anywhere, with no repo to delete', async () => {
    renderMenu({ cantrips });

    await userEvent.keyboard(CTRL_K);

    expect(chip('All repositories')).toBeInTheDocument();
    expect(screen.getByLabelText(SEARCH_CANTRIPS)).toHaveFocus();
    expect(screen.getByText('Fleet')).toBeInTheDocument();
    expect(screen.getByText('Show dirty repos')).toBeInTheDocument();
    expect(screen.getByText('Reset everything')).toBeInTheDocument();
    expect(screen.queryByText('Nightly sweep')).not.toBeInTheDocument();
    expect(screen.queryByText('Push branch')).not.toBeInTheDocument();
    expect(screen.queryByText('Delete Repository')).not.toBeInTheDocument();
    expect(apiMock.checkCantripAvailability).not.toHaveBeenCalled();
  });

  it('runs a fleet cantrip through the fleet runner', async () => {
    const onRunFleet = vi.fn();
    renderMenu({ cantrips, onRunFleet });
    await userEvent.keyboard(CTRL_K);

    await userEvent.click(screen.getByText('Show dirty repos'));

    await waitFor(() => expect(onRunFleet).toHaveBeenCalledWith('arc cantrip run dirty'));
    expect(screen.queryByLabelText(SEARCH_CANTRIPS)).not.toBeInTheDocument();
  });

  it('asks before a fleet cantrip that needs confirmation', async () => {
    const onRunFleet = vi.fn();
    confirmMock.mockResolvedValueOnce(false);
    renderMenu({ cantrips, onRunFleet });
    await userEvent.keyboard(CTRL_K);

    await userEvent.click(screen.getByText('Reset everything'));

    expect(confirmMock).toHaveBeenCalledWith({
      title: 'Run fleet cantrip',
      description: 'Run "Reset everything" across ALL repos?',
      confirmLabel: 'Run',
      variant: 'destructive',
    });
    expect(onRunFleet).not.toHaveBeenCalled();
  });

  it('starts on the card under the pointer and forgets it when the pointer leaves', async () => {
    renderMenu({ cantrips });

    await userEvent.hover(screen.getByTitle('Cantrips (Ctrl+K)'));
    await userEvent.keyboard(CTRL_K);
    expect(chip('acme')).toBeInTheDocument();
    expect(screen.getByText('Push branch')).toBeInTheDocument();

    await userEvent.keyboard('{Escape}');
    await userEvent.hover(screen.getByText('elsewhere'));
    await userEvent.keyboard(CTRL_K);
    expect(chip('All repositories')).toBeInTheDocument();
  });

  it('starts on the repository whose page is open', async () => {
    renderMenu({ cantrips, path: '/repo/repo-2' });

    await userEvent.keyboard(CTRL_K);

    expect(chip('beta')).toBeInTheDocument();
  });

  it('switches target with Tab, searching repositories by name', async () => {
    const onRunInTerminal = vi.fn();
    renderMenu({ cantrips, onRunInTerminal });
    await userEvent.keyboard(CTRL_K);

    await userEvent.keyboard('{Tab}');
    expect(screen.getByText('Run on')).toBeInTheDocument();
    expect(screen.getByText('current')).toBeInTheDocument();
    expect(screen.queryByText('Show dirty repos')).not.toBeInTheDocument();

    await userEvent.type(screen.getByLabelText(SEARCH_REPOS), 'zzz');
    expect(screen.getByText('No repositories match')).toBeInTheDocument();

    await userEvent.clear(screen.getByLabelText(SEARCH_REPOS));
    await userEvent.type(screen.getByLabelText(SEARCH_REPOS), 'acm{Enter}');

    expect(chip('acme')).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText(SEARCH_CANTRIPS), '{Enter}');
    await waitFor(() => expect(onRunInTerminal).toHaveBeenCalledWith(repoProps.repoId, expect.any(String)));
  });

  it('picks a target with the arrow keys and the mouse', async () => {
    renderMenu({ cantrips });
    await userEvent.keyboard(CTRL_K);

    await userEvent.click(chip('All repositories'));
    expect(screen.getByLabelText(SEARCH_REPOS)).toHaveFocus();
    await userEvent.keyboard('{ArrowDown}{ArrowDown}{Enter}');
    expect(chip('beta')).toBeInTheDocument();

    await userEvent.click(chip('beta'));
    await userEvent.click(screen.getByRole('button', { name: 'All repositories' }));
    expect(chip('All repositories')).toBeInTheDocument();
    expect(screen.getByText('Show dirty repos')).toBeInTheDocument();
  });

  it('leaves the picker with Escape or Tab without closing the palette', async () => {
    renderMenu({ cantrips });
    await userEvent.keyboard(CTRL_K);

    await userEvent.type(screen.getByLabelText(SEARCH_CANTRIPS), '{Tab}');
    await userEvent.keyboard('{Escape}');
    expect(screen.getByLabelText(SEARCH_CANTRIPS)).toBeInTheDocument();

    await userEvent.type(screen.getByLabelText(SEARCH_CANTRIPS), '{Tab}');
    await userEvent.type(screen.getByLabelText(SEARCH_REPOS), '{Tab}');
    expect(screen.getByLabelText(SEARCH_CANTRIPS)).toBeInTheDocument();

    await userEvent.keyboard('{Escape}');
    expect(screen.queryByLabelText(SEARCH_CANTRIPS)).not.toBeInTheDocument();
  });
});

describe('shortcutTarget', () => {
  const card = document.createElement('div');
  card.setAttribute('data-repo-card', 'focused');
  const inner = card.appendChild(document.createElement('button'));

  it.each([
    { name: 'the focused card first', focused: inner, hovered: 'hovered', path: '/repo/open', expected: 'focused' },
    { name: 'then the hovered card', focused: document.createElement('input'), hovered: 'hovered', path: '/repo/open', expected: 'hovered' },
    { name: 'then the open repository', focused: null, hovered: null, path: '/repo/open/files', expected: 'open' },
    { name: 'else every repository', focused: null, hovered: null, path: '/stats', expected: null },
  ])('picks $name', ({ focused, hovered, path, expected }) => {
    expect(shortcutTarget(focused, hovered, path)).toBe(expected);
  });

  it('reads no repository from an element outside a card', () => {
    expect(cardRepoId(document.createElement('div'))).toBeNull();
    expect(cardRepoId(undefined)).toBeNull();
  });
});

describe('isPaletteShortcut', () => {
  it.each([
    { key: 'k', ctrlKey: true, metaKey: false, expected: true },
    { key: 'K', ctrlKey: false, metaKey: true, expected: true },
    { key: 'k', ctrlKey: false, metaKey: false, expected: false },
    { key: 'j', ctrlKey: true, metaKey: false, expected: false },
  ])('is $expected for $key ctrl=$ctrlKey meta=$metaKey', ({ expected, ...event }) => {
    expect(isPaletteShortcut(event)).toBe(expected);
  });
});

describe('stepIndex', () => {
  it.each([
    { current: 0, delta: 1, count: 3, expected: 1 },
    { current: 2, delta: 1, count: 3, expected: 0 },
    { current: 0, delta: -1, count: 3, expected: 2 },
    { current: 0, delta: 1, count: 0, expected: 0 },
  ])('steps $current by $delta of $count to $expected', ({ current, delta, count, expected }) => {
    expect(stepIndex(current, delta, count)).toBe(expected);
  });
});
