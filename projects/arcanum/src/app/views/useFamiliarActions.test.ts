import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Familiar } from '../api/client';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import { useFamiliarActions } from './useFamiliarActions';

const mocks = vi.hoisted(() => ({
  api: { openTerminal: vi.fn(), resumeSession: vi.fn(), removeWorktree: vi.fn(), pruneWorktrees: vi.fn() },
  toast: { success: vi.fn(), error: vi.fn() },
  confirm: vi.fn(),
  writeText: vi.fn(),
}));

vi.mock('../api/client', async (original) => ({
  ...(await original<typeof import('../api/client')>()),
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
    expect(mocks.toast.success).toHaveBeenCalled();
  });

  it.each([
    { thrown: new Error('no zellij'), want: 'Failed to open terminal: no zellij' },
    { thrown: 'x', want: 'Failed to open terminal: unknown error' },
  ])('reports $want', async ({ thrown, want }) => {
    mocks.api.openTerminal.mockRejectedValue(thrown);
    await run((a) => a.onOpenTerminal(parked));
    expect(mocks.toast.error).toHaveBeenCalledWith(want);
  });
});

describe('resume', () => {
  it.each([
    { response: { method: 'zellij-pane', session: 'main' }, want: 'Resumed in Zellij session main', copied: undefined },
    { response: { method: 'zellij-pane' }, want: 'Resumed in a Zellij pane', copied: undefined },
    { response: { method: 'clipboard', command: 'claude --resume x' }, want: 'Resume command copied to the clipboard', copied: 'claude --resume x' },
    { response: { method: 'clipboard' }, want: 'Resume command copied to the clipboard', copied: '' },
  ])('says $want', async ({ response, want, copied }) => {
    mocks.api.resumeSession.mockResolvedValue(response);
    await run((a) => a.onResume(waiting));
    expect(mocks.api.resumeSession).toHaveBeenCalledWith(waiting.session!.id);
    expect(mocks.toast.success).toHaveBeenCalledWith(want);
    if (copied !== undefined) expect(mocks.writeText).toHaveBeenCalledWith(copied);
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
  it.each(['onOpenTerminal', 'onResume', 'onRemove'] as const)('%s does nothing', async (action) => {
    await run((a) => a[action](bare));
    expect(Object.values(mocks.api).flatMap((f) => f.mock.calls)).toEqual([]);
  });
});
