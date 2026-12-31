import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, SESSION_LIVE_CODE, type Familiar } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { openInEditor, useFamiliarActions } from './useFamiliarActions';

const mocks = vi.hoisted(() => ({
  api: { openTerminal: vi.fn(), openRepoInEditor: vi.fn(), openWorktreeInEditor: vi.fn(), resumeSession: vi.fn(), removeWorktree: vi.fn(), pruneWorktrees: vi.fn() },
  toast: { success: vi.fn(), info: vi.fn(), error: vi.fn() },
  confirm: vi.fn(),
  writeText: vi.fn(),
}));

vi.mock('../../api/client', async (original) => ({
  ...(await original<typeof import('../../api/client')>()),
  api: mocks.api,
}));
vi.mock('sonner', () => ({ toast: mocks.toast }));
vi.mock('@loom/ui/confirm-dialog', () => ({ useConfirmDialog: () => [null, mocks.confirm] }));

const { rows } = FIXTURE_FAMILIARS;
const [waiting, onMain, , atRisk, parked] = rows;
const reload = vi.fn();

async function run(call: (a: ReturnType<typeof useFamiliarActions>['actions']) => void) {
  const { result } = renderHook(() => useFamiliarActions(reload));
  await act(async () => { call(result.current.actions); });
}

beforeEach(() => {
  vi.resetAllMocks();
  mocks.confirm.mockResolvedValue(true);
  mocks.api.openTerminal.mockResolvedValue({ method: 'terminal-emulator', terminal: 'ghostty' });
  mocks.api.pruneWorktrees.mockResolvedValue({ removed: ['a'], skipped: [] });
  Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: mocks.writeText } });
});

describe('terminal', () => {
  it.each([
    { row: parked, path: parked.worktree!.path },
    { row: onMain, path: undefined },
  ])('opens $row.repoName at $path', async ({ row, path }) => {
    await run((a) => a.onOpenTerminal(row));
    expect(mocks.api.openTerminal).toHaveBeenCalledWith(row.repoId, path);
    expect(mocks.toast.success).toHaveBeenCalledWith('Opened a ghostty window');
  });

  it.each([
    { thrown: new Error('no emulator'), want: 'Failed to open terminal: no emulator' },
    { thrown: 'x', want: 'Failed to open terminal: unknown error' },
  ])('reports $want', async ({ thrown, want }) => {
    mocks.api.openTerminal.mockRejectedValue(thrown);
    await run((a) => a.onOpenTerminal(parked));
    expect(mocks.toast.error).toHaveBeenCalledWith(want);
  });
});

describe('editor', () => {
  it.each([
    { what: 'a linked worktree', worktree: parked.worktree, linked: true },
    { what: 'the main checkout', worktree: onMain.worktree, linked: false },
    { what: 'no worktree', worktree: undefined, linked: false },
  ])('opens $what', async ({ worktree, linked }) => {
    await openInEditor('r1', worktree);
    if (linked) expect(mocks.api.openWorktreeInEditor).toHaveBeenCalledWith('r1', worktree!.path);
    else expect(mocks.api.openRepoInEditor).toHaveBeenCalledWith('r1');
  });
});

describe('open session', () => {
  const COPIED = 'No terminal window could be opened. The command to resume the session is on the clipboard';
  it.each([
    { response: { method: 'terminal-emulator', terminal: 'ghostty' }, want: 'Opened a ghostty window', copied: undefined },
    { response: { method: 'clipboard', command: 'claude --resume x' }, want: COPIED, copied: 'claude --resume x' },
    { response: { method: 'clipboard' }, want: COPIED, copied: '' },
  ])('says $want', async ({ response, want, copied }) => {
    mocks.api.resumeSession.mockResolvedValue(response);
    await run((a) => a.onOpenSession(waiting));
    expect(mocks.api.resumeSession).toHaveBeenCalledWith(waiting.session!.id);
    expect(mocks.toast.success).toHaveBeenCalledWith(want);
    if (copied !== undefined) expect(mocks.writeText).toHaveBeenCalledWith(copied);
  });

  it('says where a session that is still running is', async () => {
    const where = 'This session is already running: process 12 in /srv/demo';
    mocks.api.resumeSession.mockRejectedValue(new ApiError(409, where, SESSION_LIVE_CODE));
    await run((a) => a.onOpenSession(waiting));
    expect(mocks.toast.info).toHaveBeenCalledWith(where);
    expect(mocks.toast.error).not.toHaveBeenCalled();
  });

  it.each([
    { thrown: new ApiError(409, 'its directory is gone'), want: 'Failed to open session: its directory is gone' },
    { thrown: new Error('offline'), want: 'Failed to open session: offline' },
  ])('reports $want', async ({ thrown, want }) => {
    mocks.api.resumeSession.mockRejectedValue(thrown);
    await run((a) => a.onOpenSession(waiting));
    expect(mocks.toast.error).toHaveBeenCalledWith(want);
  });
});

describe('remove', () => {
  it.each([
    { kind: 'a clean worktree', row: parked, force: false },
    { kind: 'uncommitted work', row: atRisk, force: true },
    { kind: 'a locked worktree', row: { ...parked, worktree: { ...parked.worktree!, locked: true } }, force: true },
  ])('removes $kind with force $force and reloads', async ({ row, force }) => {
    await run((a) => a.onRemove(row));
    expect(mocks.api.removeWorktree).toHaveBeenCalledWith(row.repoId, row.worktree!.path, force);
    expect(reload).toHaveBeenCalled();
  });

  it('does nothing when not confirmed', async () => {
    mocks.confirm.mockResolvedValue(false);
    await run((a) => a.onRemove(parked));
    await run((a) => a.onPrune('repo-kite', 'paper-kite'));
    expect(mocks.api.removeWorktree).not.toHaveBeenCalled();
    expect(mocks.api.pruneWorktrees).not.toHaveBeenCalled();
  });
});

describe('prune', () => {
  it('reports what was removed and reloads', async () => {
    await run((a) => a.onPrune('repo-kite', 'paper-kite'));
    expect(mocks.toast.success).toHaveBeenCalledWith('Pruned 1, skipped 0');
    expect(reload).toHaveBeenCalled();
  });
});

describe('rows without what an action needs', () => {
  const bare: Familiar = { id: 'x', state: 'parked', origin: 'user' };
  it.each(['onOpenTerminal', 'onOpenSession', 'onRemove'] as const)('%s does nothing', async (action) => {
    await run((a) => a[action](bare));
    expect(Object.values(mocks.api).flatMap((f) => f.mock.calls)).toEqual([]);
  });
});

describe('open', () => {
  const clicked: string[] = [];
  beforeEach(() => {
    clicked.length = 0;
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push(this.href);
    });
    mocks.api.resumeSession.mockResolvedValue({ method: 'terminal-emulator', terminal: 'ghostty' });
  });

  it('follows the desktop app link for a session it runs', async () => {
    await run((a) => a.onOpen(waiting));
    expect(clicked).toEqual([`claude://code/continue?session=${waiting.session!.hostSessionId}`]);
    expect(mocks.api.resumeSession).not.toHaveBeenCalled();
  });

  it('asks the server for a terminal session', async () => {
    await run((a) => a.onOpen(onMain));
    expect(mocks.api.resumeSession).toHaveBeenCalledWith(onMain.session!.id);
    expect(clicked).toEqual([]);
  });

  it('does nothing without a session', async () => {
    await run((a) => a.onOpen(parked));
    expect(mocks.api.resumeSession).not.toHaveBeenCalled();
    expect(clicked).toEqual([]);
  });
});

describe('copy path', () => {
  it.each([
    { row: parked, path: parked.worktree!.path },
    { row: FIXTURE_FAMILIARS.unattached[0], path: '/srv/demo/scratch' },
  ])('copies $path', async ({ row, path }) => {
    await run((a) => a.onCopyPath(row));
    expect(mocks.writeText).toHaveBeenCalledWith(path);
    expect(mocks.toast.success).toHaveBeenCalledWith('Path copied');
  });

  it('copies nothing for a row without a directory', async () => {
    await run((a) => a.onCopyPath({ id: 'x', state: 'parked', origin: 'user' }));
    expect(mocks.writeText).not.toHaveBeenCalled();
  });

  it('says why a copy failed', async () => {
    mocks.writeText.mockRejectedValue(new Error('not allowed'));
    await run((a) => a.onCopyPath(parked));
    expect(mocks.toast.error).toHaveBeenCalledWith('Copy failed: not allowed');
  });
});
