import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, renderHook, waitFor } from '@testing-library/react';
import { FIXTURE_PR } from '../skins/fixturePR';
import { DEFAULT_DISPLAY_FIELDS } from '../components/pr/PRRows';
import type { SearchPRInfo } from '../api/client';
import { usePullRequests } from './usePullRequests';

const apiMock = vi.hoisted(() => ({
  listAssignedPRs: vi.fn(),
  getConfig: vi.fn(),
  bulkPRAction: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({ success: vi.fn(), warning: vi.fn(), error: vi.fn() }));

vi.mock('sonner', () => ({ toast: toastMock }));
vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('../api/notifications', () => ({ subscribeToNotificationMessages: () => () => {} }));

const pr = (number: number, over: Partial<SearchPRInfo> = {}): SearchPRInfo => ({
  ...FIXTURE_PR,
  number,
  title: `change ${number}`,
  role: 'reviewer',
  author: 'them',
  ...over,
});

const MINE = pr(1, { role: 'author', author: 'me' });
const SELF_ASSIGNED = pr(2, { role: 'assignee', author: 'me' });
const FAILING = pr(3, { checkStatus: 'fail', title: 'broken build' });
const BUMP = pr(4, { author: 'dependabot[bot]', headBranch: 'dependabot/npm/x' });
const ALL = [MINE, SELF_ASSIGNED, FAILING, BUMP];

const numbers = (prs: readonly SearchPRInfo[]) => prs.map((p) => p.number);
const ok = (...flags: boolean[]) => ({ results: flags.map((value) => ({ ok: value })) });

async function renderList(query = '') {
  const hook = renderHook(({ q }) => usePullRequests(q), { initialProps: { q: query } });
  await waitFor(() => expect(hook.result.current.loading).toBe(false));
  return hook;
}

describe('usePullRequests', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    apiMock.listAssignedPRs.mockResolvedValue({ prs: ALL });
    apiMock.getConfig.mockResolvedValue({});
    apiMock.bulkPRAction.mockResolvedValue(ok(true));
  });

  it('loads the list with default display settings', async () => {
    const { result } = await renderList();
    expect(result.current).toMatchObject({
      totalCount: 4,
      error: '',
      displayFields: DEFAULT_DISPLAY_FIELDS,
      expandedView: false,
      layout: 'current',
      hasDependabot: true,
    });
  });

  it('takes display settings from the config', async () => {
    const fields = { ...DEFAULT_DISPLAY_FIELDS, age: false };
    apiMock.getConfig.mockResolvedValue({ pr_display: fields, pr_expanded_view: true, pr_layout: 'c' });
    const { result } = await renderList();
    await waitFor(() => expect(result.current.layout).toBe('c'));
    expect(result.current.displayFields).toEqual(fields);
    expect(result.current.expandedView).toBe(true);
  });

  it('keeps the defaults when the config cannot be read', async () => {
    apiMock.getConfig.mockRejectedValue(new Error('no config'));
    const { result } = await renderList();
    expect(result.current.layout).toBe('current');
  });

  it('copes with a response carrying no list', async () => {
    apiMock.listAssignedPRs.mockResolvedValue({});
    const { result } = await renderList();
    expect(result.current.prs).toEqual([]);
  });

  it.each([
    [new Error('rate limited'), 'rate limited'],
    ['boom', 'Failed to load PRs'],
  ])('reports a failed load (%s) and recovers on retry', async (failure, message) => {
    apiMock.listAssignedPRs.mockRejectedValueOnce(failure);
    const { result } = await renderList();
    expect(result.current.error).toBe(message);

    await act(async () => result.current.onRetry());
    expect(result.current.error).toBe('');
    expect(result.current.totalCount).toBe(4);
  });

  it('forces a refresh', async () => {
    const { result } = await renderList();
    await act(async () => result.current.onRefresh());
    expect(apiMock.listAssignedPRs).toHaveBeenLastCalledWith(true);
  });

  it.each([
    ['BROKEN', [3]],
    ['#4', [4]],
    ['dependabot/npm', [4]],
    ['   ', [1, 2, 3, 4]],
    ['nothing matches', []],
  ])('filters by the search %j', async (query, want) => {
    const { result } = await renderList(query);
    expect(numbers(result.current.prs)).toEqual(want);
  });

  it('hides failing pull requests and remembers the choice', async () => {
    const first = await renderList();
    act(() => first.result.current.onToggleHideFailing());
    expect(numbers(first.result.current.prs)).toEqual([1, 2, 4]);
    first.unmount();

    const second = await renderList();
    expect(second.result.current.hideFailing).toBe(true);
  });

  it('shows Dependabot only, selecting its passing pull requests, then clears', async () => {
    const { result } = await renderList();
    act(() => result.current.onToggleDependabotOnly());
    expect(numbers(result.current.prs)).toEqual([4]);
    expect(result.current.isSelected(BUMP)).toBe(true);
    expect(result.current.selectedCount).toBe(1);

    act(() => result.current.onToggleDependabotOnly());
    expect(result.current.selectedCount).toBe(0);
  });

  it('knows the user\'s own pull requests, including self-assigned ones', async () => {
    const { result } = await renderList();
    expect(ALL.filter(result.current.isMine)).toEqual([MINE, SELF_ASSIGNED]);
  });

  it('claims nothing as the user\'s when no row is marked as authored', async () => {
    apiMock.listAssignedPRs.mockResolvedValue({ prs: [SELF_ASSIGNED, FAILING] });
    const { result } = await renderList();
    expect(result.current.prs.filter(result.current.isMine)).toEqual([]);
  });

  it('toggles a selection on and off', async () => {
    const { result } = await renderList();
    act(() => result.current.onToggle(MINE));
    expect(result.current.isSelected(MINE)).toBe(true);
    act(() => result.current.onToggle(MINE));
    expect(result.current.isSelected(MINE)).toBe(false);
  });

  it('does nothing when no listed pull request is selected', async () => {
    const { result } = await renderList();
    await act(async () => result.current.onBulkAction('auto-approve'));
    expect(apiMock.bulkPRAction).not.toHaveBeenCalled();
  });

  it('acts only on the selected pull requests among those given', async () => {
    const { result } = await renderList();
    act(() => result.current.onToggle(MINE));
    act(() => result.current.onToggle(FAILING));
    await act(async () => result.current.onBulkAction('auto-approve', [FAILING]));
    expect(apiMock.bulkPRAction).toHaveBeenCalledWith('auto-approve', [{ number: 3, repo: FAILING.repoFullName }]);
  });

  it.each([
    ['auto-approve' as const, ok(true), 'success', 'Approved 1 PR'],
    ['auto-complete' as const, ok(true, true), 'success', 'Auto-merge set for 2 PRs'],
    ['auto-complete' as const, ok(true, false), 'warning', '1 succeeded, 1 failed'],
  ])('reports the outcome of %s and reloads', async (action, response, kind, message) => {
    apiMock.bulkPRAction.mockResolvedValue(response);
    const { result } = await renderList();
    act(() => result.current.onToggle(MINE));
    await act(async () => result.current.onBulkAction(action));
    expect(toastMock[kind as 'success' | 'warning']).toHaveBeenCalledWith(message);
    expect(result.current.selectedCount).toBe(0);
    expect(apiMock.listAssignedPRs).toHaveBeenCalledTimes(2);
  });

  it.each([
    [new Error('forbidden'), 'forbidden'],
    ['boom', 'Bulk action failed'],
  ])('keeps the selection when the action fails (%s)', async (failure, message) => {
    apiMock.bulkPRAction.mockRejectedValue(failure);
    const { result } = await renderList();
    act(() => result.current.onToggle(MINE));
    await act(async () => result.current.onBulkAction('auto-approve'));
    expect(toastMock.error).toHaveBeenCalledWith(message);
    expect(result.current.selectedCount).toBe(1);
    expect(result.current.bulkLoading).toBe(false);
  });
});
