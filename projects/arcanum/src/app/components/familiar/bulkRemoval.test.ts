// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { toast } from 'sonner';
import { api, type WorktreeInfo } from '../../api/client';
import {
  bulkRemoveConfirmation,
  bulkRemoveDescription,
  removeWorktreesInBulk,
  reportBulkRemoval,
  worktreeNeedsForce,
} from './bulkRemoval';

vi.mock('sonner', () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
vi.mock('../../api/client', () => ({ api: { removeWorktree: vi.fn() } }));

const remove = vi.mocked(api.removeWorktree);

function makeWorktree(over: Partial<WorktreeInfo>): WorktreeInfo {
  return {
    path: '/repos/a',
    branch: 'a',
    head: 'abc123',
    isMain: false,
    locked: false,
    detached: false,
    status: 'clean',
    uncommittedChanges: 0,
    ahead: 0,
    behind: 0,
    ...over,
  } as WorktreeInfo;
}

const clean = makeWorktree({ path: '/repos/clean', branch: 'feature/clean' });
const dirty = makeWorktree({ path: '/repos/dirty', branch: 'feature/dirty', uncommittedChanges: 1 });
const locked = makeWorktree({ path: '/repos/locked', branch: 'feature/locked', locked: true });
const conflicted = makeWorktree({ status: 'conflict' });

beforeEach(() => vi.clearAllMocks());

describe('worktreeNeedsForce', () => {
  it.each([
    { name: 'clean', worktree: clean, expected: false },
    { name: 'dirty', worktree: dirty, expected: true },
    { name: 'locked', worktree: locked, expected: true },
    { name: 'conflicted', worktree: conflicted, expected: true },
  ])('is $expected for a $name worktree', ({ worktree, expected }) => {
    expect(worktreeNeedsForce(worktree)).toBe(expected);
  });
});

describe('bulkRemoveDescription', () => {
  it.each([
    { name: 'plain, all clean', targets: [clean], force: false, expected: 'Remove 1 worktree? Branches are not deleted.' },
    { name: 'plain, some need force', targets: [clean, dirty], force: false, expected: 'Remove 2 worktrees? 1 with uncommitted changes or a lock will be skipped — use Force remove for those. Branches are not deleted.' },
    { name: 'force, all clean', targets: [clean], force: true, expected: 'Force-remove 1 worktree? Branches are not deleted.' },
    { name: 'force, one at risk', targets: [clean, dirty], force: true, expected: 'Force-remove 2 worktrees? 1 of them has uncommitted changes or is locked — that work will be permanently discarded. Branches are not deleted.' },
    { name: 'force, several at risk', targets: [dirty, locked], force: true, expected: 'Force-remove 2 worktrees? 2 of them have uncommitted changes or are locked — that work will be permanently discarded. Branches are not deleted.' },
  ])('$name', ({ targets, force, expected }) => {
    expect(bulkRemoveDescription(targets, force)).toBe(expected);
  });
});

describe('bulkRemoveConfirmation', () => {
  it.each([
    { force: false, title: 'Remove Worktrees', confirmLabel: 'Remove' },
    { force: true, title: 'Force Remove Worktrees', confirmLabel: 'Force remove' },
  ])('is destructive, with force $force', ({ force, title, confirmLabel }) => {
    expect(bulkRemoveConfirmation([clean], force)).toEqual({
      title,
      confirmLabel,
      description: bulkRemoveDescription([clean], force),
      variant: 'destructive',
    });
  });
});

describe('removeWorktreesInBulk', () => {
  it('continues past a failure and reports the last good worktree list', async () => {
    const [a, b, c] = ['a', 'b', 'c'].map((id) => makeWorktree({ path: `/repos/${id}`, branch: id }));
    remove
      .mockResolvedValueOnce({ worktrees: [b, c] as never })
      .mockRejectedValueOnce(new Error('locked'))
      .mockResolvedValueOnce({ worktrees: [b] as never });

    const result = await removeWorktreesInBulk('r1', [a, b, c], false);

    expect(result).toEqual({ removed: 2, failures: [{ path: '/repos/b', label: 'b', message: 'locked' }], worktrees: [b] });
    expect(remove.mock.calls).toEqual([
      ['r1', '/repos/a', false],
      ['r1', '/repos/b', false],
      ['r1', '/repos/c', false],
    ]);
  });
});

describe('reportBulkRemoval', () => {
  it('says how many went and why the rest did not', () => {
    reportBulkRemoval(2, [{ path: '/repos/b', label: 'b', message: 'locked' }]);
    expect(toast.success).toHaveBeenCalledWith('Removed 2 worktrees');
    expect(toast.error).toHaveBeenCalledWith('Failed to remove 1: b (locked)');
  });

  it('says nothing of what did not happen', () => {
    reportBulkRemoval(0, []);
    expect(toast.success).not.toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();
  });
});
