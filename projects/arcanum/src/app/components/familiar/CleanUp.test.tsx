import { act, fireEvent, render, screen } from '@testing-library/react';
import { toast } from 'sonner';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Familiar, WorktreeState } from '../../api/client';
import { FIXTURE_FAMILIARS } from '../../skins/fixtureFamiliars';
import { CleanUp } from './CleanUp';
import { cleanUpTargets } from './cleanUp';

const mocks = vi.hoisted(() => ({ pruneWorktrees: vi.fn() }));

vi.mock('../../api/client', () => ({ api: { pruneWorktrees: mocks.pruneWorktrees } }));
vi.mock('sonner', () => ({ toast: { success: vi.fn() } }));

const { worktree } = FIXTURE_FAMILIARS.rows[4];
let serial = 0;
const row = (repoId: string, state: WorktreeState, extra: Partial<Familiar> = {}): Familiar => ({
  id: `row-${serial++}`,
  state,
  origin: 'user',
  repoId,
  repoName: repoId === 'twin' ? 'kite' : repoId,
  worktree,
  cleanup: { wouldRemove: (state === 'landed' || state === 'orphaned') && !extra.session },
  ...extra,
});

const ROWS = [
  row('kite', 'landed'),
  row('kite', 'orphaned'),
  row('lantern', 'landed'),
  row('lantern', 'parked', { nothingToLose: true }),
  row('moth', 'parked', { nothingToLose: true }),
  row('moth', 'parked'),
  row('wren', 'active'),
];

const ok = (removed: number, skipped: Array<{ path: string; reason: string }> = []) => ({
  removed: Array<string>(removed).fill('/x'),
  skipped,
  worktrees: [],
});
const button = () => screen.queryByRole('button', { name: /^Clean up/ });
const click = async (name: string | RegExp) => {
  await act(async () => { fireEvent.click(screen.getByRole('button', { name })); });
};
const onDone = vi.fn();

describe('cleanUpTargets', () => {
  it('counts stale and spare parked worktrees per repository', () => {
    expect(cleanUpTargets(ROWS)).toEqual([
      { repoId: 'kite', name: 'kite', stale: 2, parked: 0 },
      { repoId: 'lantern', name: 'lantern', stale: 1, parked: 1 },
      { repoId: 'moth', name: 'moth', stale: 0, parked: 1 },
    ]);
  });

  it('counts only what the server says a prune takes', () => {
    const locked = row('kite', 'landed', { cleanup: { wouldRemove: false, keptReason: 'it is locked' } });
    expect(cleanUpTargets([locked, row('kite', 'orphaned')])).toEqual([{ repoId: 'kite', name: 'kite', stale: 1, parked: 0 }]);
    expect(cleanUpTargets([locked])).toEqual([]);
  });

  it('tells same names apart and ignores rows outside a repository', () => {
    const rows = [row('kite', 'landed'), row('twin', 'landed'), { ...row('x', 'landed'), repoId: undefined }];
    expect(cleanUpTargets(rows).map((t) => t.name)).toEqual(['kite', 'kite (twin)']);
  });
});

describe('CleanUp', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    mocks.pruneWorktrees.mockResolvedValue(ok(1));
  });

  it.each([
    { name: 'no rows', rows: [] },
    { name: 'only parked rows with something to lose', rows: [row('moth', 'parked')] },
    { name: 'a landed row with a session', rows: [row('kite', 'landed', { session: FIXTURE_FAMILIARS.rows[0].session })] },
  ])('is hidden with $name', ({ rows }) => {
    render(<CleanUp rows={rows} onDone={onDone} />);
    expect(button()).toBeNull();
  });

  const spare = () => [
    row('moth', 'parked', { nothingToLose: true }),
    row('wren', 'parked', { nothingToLose: true }),
    row('wren', 'parked', { nothingToLose: true }),
  ];

  it.each([
    { repoName: undefined, label: 'Clean up (3 parked)' },
    { repoName: 'wren', label: 'Clean up wren (3 parked)' },
  ])('offers parked worktrees alone as "$label"', ({ repoName, label }) => {
    render(<CleanUp rows={spare()} repoName={repoName} onDone={onDone} />);
    expect(button()).toHaveTextContent(label);
  });

  it.each([
    { repoName: undefined, label: 'Clean up (1)' },
    { repoName: 'kite', label: 'Clean up kite (1)' },
  ])('counts only the stale ones beside parked ones as "$label"', ({ repoName, label }) => {
    render(<CleanUp rows={[row('kite', 'landed'), row('kite', 'parked', { nothingToLose: true })]} repoName={repoName} onDone={onDone} />);
    expect(button()).toHaveTextContent(label);
  });

  it('lists parked worktrees alone and takes them on confirming, without a tick', async () => {
    render(<CleanUp rows={spare()} onDone={onDone} />);
    await click('Clean up (3 parked)');
    const dialog = screen.getByRole('alertdialog');
    expect(dialog).toHaveTextContent('Remove the parked worktrees of these repositories?');
    expect(dialog).toHaveTextContent('Remove 3 parked worktrees with nothing to lose (clean, with nothing unpushed)');
    expect(dialog).toHaveTextContent('are deleted too');
    expect(dialog).not.toHaveTextContent('landed');
    expect(screen.queryByRole('checkbox')).toBeNull();
    expect(screen.getAllByRole('listitem').map((li) => li.textContent)).toEqual(['moth1 parked', 'wren2 parked']);
    expect(mocks.pruneWorktrees).not.toHaveBeenCalled();
    await click('Clean up');
    expect(mocks.pruneWorktrees.mock.calls).toEqual(['moth', 'wren'].map((id) => [id, { includeParked: true }]));
  });

  it('speaks of one parked worktree in the singular', async () => {
    render(<CleanUp rows={[row('moth', 'parked', { nothingToLose: true })]} onDone={onDone} />);
    await click('Clean up (1 parked)');
    expect(screen.getByRole('alertdialog')).toHaveTextContent('Remove 1 parked worktree with nothing to lose');
  });

  it('counts the landed and orphaned rows and lists them per repository', async () => {
    render(<CleanUp rows={ROWS} onDone={onDone} />);
    expect(button()).toHaveTextContent('Clean up (3)');
    await click('Clean up (3)');
    expect(screen.getByRole('alertdialog')).toHaveTextContent('are deleted too');
    expect(screen.getAllByRole('listitem').map((li) => li.textContent)).toEqual(['kite2 worktrees', 'lantern1 worktree']);
    expect(screen.getByRole('checkbox')).not.toBeChecked();
    expect(screen.getByRole('alertdialog')).toHaveTextContent('Also remove 2 parked worktrees with nothing to lose');
  });

  it('offers no tick without spare parked worktrees', async () => {
    render(<CleanUp rows={[row('kite', 'landed')]} onDone={onDone} />);
    await click('Clean up (1)');
    expect(screen.queryByRole('checkbox')).toBeNull();
  });

  it('does nothing when cancelled', async () => {
    render(<CleanUp rows={ROWS} onDone={onDone} />);
    await click('Clean up (3)');
    await click('Cancel');
    expect(mocks.pruneWorktrees).not.toHaveBeenCalled();
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it.each([
    { tick: false, calls: ['kite', 'lantern'], summary: 'Removed 2, kept 0' },
    { tick: true, calls: ['kite', 'lantern', 'moth'], summary: 'Removed 3, kept 0' },
  ])('prunes $calls with includeParked $tick', async ({ tick, calls, summary }) => {
    render(<CleanUp rows={ROWS} onDone={onDone} />);
    await click('Clean up (3)');
    if (tick) {
      fireEvent.click(screen.getByRole('checkbox'));
      expect(screen.getAllByRole('listitem').map((li) => li.textContent)).toEqual([
        'kite2 worktrees',
        'lantern1 worktree and 1 parked',
        'moth1 parked',
      ]);
    }
    await click('Clean up');
    expect(mocks.pruneWorktrees.mock.calls).toEqual(calls.map((id) => [id, { includeParked: tick }]));
    expect(toast.success).toHaveBeenCalledWith(summary);
    expect(onDone).toHaveBeenCalled();
  });

  it('leaves the button count at the landed and orphaned rows when ticked', async () => {
    render(<CleanUp rows={ROWS} onDone={onDone} />);
    await click('Clean up (3)');
    fireEvent.click(screen.getByRole('checkbox'));
    await click('Cancel');
    expect(button()).toHaveTextContent('Clean up (3)');
    await click('Clean up (3)');
    expect(screen.getByRole('checkbox')).not.toBeChecked();
  });

  it.each([
    { thrown: new Error('git is busy'), why: 'git is busy' },
    { thrown: 'x', why: 'unknown error' },
  ])('goes on after a failure and names it: $why', async ({ thrown, why }) => {
    mocks.pruneWorktrees
      .mockRejectedValueOnce(thrown)
      .mockResolvedValueOnce(ok(5, [{ path: '/srv/w', reason: 'it is locked' }]));
    render(<CleanUp rows={ROWS} onDone={onDone} />);
    await click('Clean up (3)');
    await click('Clean up');
    const report = screen.getByRole('alertdialog');
    expect(report).toHaveTextContent('Removed 5, kept 1');
    expect(report).toHaveTextContent('Could not clean up kite.');
    expect(report).toHaveTextContent(`kite: ${why}`);
    expect(report).toHaveTextContent('lantern: it is locked/srv/w');
    expect(toast.success).not.toHaveBeenCalled();
    await click('Close');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('shows the kept reasons without a failure, and is disabled while it runs', async () => {
    let finish!: (value: ReturnType<typeof ok>) => void;
    mocks.pruneWorktrees.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
    render(<CleanUp rows={[row('kite', 'landed')]} onDone={onDone} />);
    await click('Clean up (1)');
    await click('Clean up');
    expect(button()).toBeDisabled();
    await act(async () => { finish(ok(0, [{ path: '/srv/w', reason: 'a session is in it' }])); });
    expect(screen.getByRole('alertdialog')).toHaveTextContent('These worktrees were kept.');
  });
});
