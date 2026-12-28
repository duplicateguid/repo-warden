/** Several rows at once, on the page with its real table and pane. */
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type Familiar, type FamiliarsResponse } from '../api/client';
import { BULK_SELECTION_LABEL } from '../components/familiar/FamiliarBulkSelection';
import { DETAILS_LABEL } from '../components/familiar/FamiliarDetails';
import { UNSELECTABLE_PREFIX } from '../components/familiar/familiarColumns';
import { useEscapeToHome } from '../hooks/useEscapeToHome';
import { ShellProvider } from '../shell/ShellContext';
import { FIXTURE_FAMILIARS } from '../skins/fixtureFamiliars';
import type { FamiliarsState } from './useFamiliars';
import { FamiliarsView } from './FamiliarsView';

const confirmMock = vi.hoisted(() => vi.fn());
vi.mock('@loom/ui/confirm-dialog', () => ({ useConfirmDialog: () => [null, confirmMock] }));
vi.mock('../shell/ShellContext', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shell/ShellContext')>()),
  useTopbar: vi.fn(),
}));

const base = FIXTURE_FAMILIARS.rows.find((row) => !row.session && row.worktree && !row.worktree.isMain)!;

/** A parked worktree without a session, or with `over`. */
function parked(id: string, repoId: string, over: Partial<NonNullable<Familiar['worktree']>> = {}): Familiar {
  return {
    ...base,
    id,
    repoId,
    state: 'parked',
    stateSince: undefined,
    session: undefined,
    worktree: { ...base.worktree!, path: `/repos/${id}`, branch: `branch-${id}`, locked: false, status: 'clean', uncommittedChanges: 0, ...over },
  };
}

const a = parked('a', 'r1');
const b = parked('b', 'r1', { uncommittedChanges: 2 });
const c = parked('c', 'r2');
const busy: Familiar = { ...parked('d', 'r1'), session: FIXTURE_FAMILIARS.rows[0].session };
const loose: Familiar = { ...busy, id: 'e', repoId: undefined, worktree: undefined };
const main = parked('m', 'r1', { isMain: true });

const data = (rows: Familiar[] = [a, b, c, busy], unattached: Familiar[] = [loose]): FamiliarsResponse => ({
  ...FIXTURE_FAMILIARS,
  rows,
  unattached,
});

const reload = vi.fn();
const state = (response: FamiliarsResponse): FamiliarsState => ({ data: response, available: true, loading: false, error: '', reload });

/** The address, and the app's own use of Escape. */
function Address() {
  useEscapeToHome();
  const { pathname, search } = useLocation();
  return (
    <>
      <span data-testid="path">{pathname}</span>
      <span data-testid="search">{search}</span>
    </>
  );
}

const page = (response: FamiliarsResponse) => (
  <ShellProvider>
    <MemoryRouter initialEntries={['/familiars?group=repo']}>
      <FamiliarsView familiars={state(response)} />
      <Address />
    </MemoryRouter>
  </ShellProvider>
);

async function show(response = data()) {
  const view = render(page(response));
  await screen.findByRole('table');
  return view;
}

const row = (name: string) =>
  screen.getAllByRole('row').find((each) => each.getAttribute('data-familiar-row') && each.textContent?.includes(name))!;
const branch = (familiar: Familiar) => row(familiar.worktree!.branch!);
const selected = () => screen.queryAllByRole('row', { selected: true }).map((each) => each.textContent?.match(/branch-\w/)?.[0]);
const bulk = () => screen.queryByRole('complementary', { name: BULK_SELECTION_LABEL });
const button = (name: string) => within(bulk()!).getByRole('button', { name });
const click = (element: Element, keys: { ctrlKey?: boolean; metaKey?: boolean; shiftKey?: boolean } = {}) =>
  fireEvent.click(element, keys);
const path = () => screen.getByTestId('path').textContent;
const url = () => screen.getByTestId('search').textContent;

const remove = () => vi.mocked(api.removeWorktree);

describe('FamiliarsView with several rows selected', () => {
  beforeEach(() => {
    reload.mockClear();
    confirmMock.mockReset().mockResolvedValue(true);
    vi.spyOn(api, 'removeWorktree').mockResolvedValue({ worktrees: [] });
  });
  afterEach(() => vi.restoreAllMocks());

  it('says how to select several', async () => {
    await show();
    expect(screen.getByText(/Ctrl\/Cmd-click or Space selects several rows/)).toBeInTheDocument();
  });

  it.each([{ ctrlKey: true }, { metaKey: true }])('toggles rows with %o, without writing them to the address', async (keys) => {
    await show();
    click(branch(a));
    const before = url();
    click(branch(c), keys);
    expect(selected()).toEqual(['branch-a', 'branch-c']);
    expect(within(bulk()!).getByRole('heading').textContent).toBe('2 selected');
    expect(within(bulk()!).getByText('branch-c')).toBeInTheDocument();
    expect(screen.queryByRole('complementary', { name: DETAILS_LABEL })).toBeNull();
    expect(url()).toBe(before);
    click(branch(c), keys);
    expect(bulk()).toBeNull();
    expect(selected()).toEqual(['branch-a']);
  });

  it('selects the range from the last selected row with Shift, leaving out what cannot be', async () => {
    await show();
    click(branch(a));
    fireEvent.mouseDown(branch(c), { shiftKey: true });
    click(branch(c), { shiftKey: true });
    // The repository groups put b and the busy row between a and c.
    expect(selected()).toEqual(['branch-a', 'branch-b', 'branch-c']);
    // The range keeps its start.
    click(branch(b), { shiftKey: true });
    expect(selected()).toEqual(['branch-a', 'branch-b']);
  });

  it('toggles the focused row with Space, the arrows then only moving', async () => {
    await show();
    click(branch(a));
    fireEvent.keyDown(branch(a), { key: ' ' });
    fireEvent.keyDown(branch(a), { key: 'ArrowDown' });
    expect(document.activeElement).toBe(branch(b));
    expect(selected()).toEqual(['branch-a']);
    fireEvent.keyDown(branch(b), { key: ' ' });
    expect(selected()).toEqual(['branch-a', 'branch-b']);
  });

  it('returns to one row on Escape, and on a plain click', async () => {
    await show();
    click(branch(a));
    click(branch(c), { ctrlKey: true });
    fireEvent.keyDown(branch(c), { key: 'Escape' });
    expect(bulk()).toBeNull();
    expect(selected()).toEqual(['branch-c']);
    click(branch(a), { ctrlKey: true });
    click(branch(b));
    expect(bulk()).toBeNull();
    expect(selected()).toEqual(['branch-b']);
  });

  it.each([
    { where: 'on a row', target: () => branch(c) },
    { where: 'nowhere', target: () => document.body },
  ])('stays on the page for the Escape that ends the selection, with the focus $where', async ({ target }) => {
    await show();
    click(branch(a));
    click(branch(c), { ctrlKey: true });
    fireEvent.keyDown(target(), { key: 'Escape' });
    expect(bulk()).toBeNull();
    expect(path()).toBe('/familiars');
    fireEvent.keyDown(target(), { key: 'Escape' });
    expect(path()).toBe('/');
  });

  it('keeps the selection for an Escape that closes a dialog', async () => {
    await show();
    click(branch(a));
    click(branch(c), { ctrlKey: true });
    const dialog = document.createElement('div');
    dialog.setAttribute('role', 'alertdialog');
    dialog.dataset.state = 'open';
    document.body.append(dialog);
    fireEvent.keyDown(dialog, { key: 'Escape' });
    dialog.remove();
    expect(selected()).toEqual(['branch-a', 'branch-c']);
  });

  it.each([
    { what: 'a live session', blocked: busy, why: 'A live agent session is in this worktree' },
    { what: 'the main checkout', blocked: main, why: 'The main checkout is the repository itself' },
  ])('does not add a row with $what, and says why', async ({ blocked, why }) => {
    await show(data([a, blocked], []));
    click(branch(a));
    const element = branch(blocked);
    expect(element.querySelector(`[title*="${UNSELECTABLE_PREFIX}: ${why}"]`)).not.toBeNull();
    click(element, { ctrlKey: true });
    fireEvent.keyDown(element, { key: ' ' });
    expect(bulk()).toBeNull();
    expect(selected()).toEqual(['branch-a']);
  });

  it('offers Force remove only when a selected worktree needs it', async () => {
    await show();
    click(branch(a));
    click(branch(c), { ctrlKey: true });
    expect(button('Remove 2')).toBeEnabled();
    expect(within(bulk()!).queryByRole('button', { name: /Force/ })).toBeNull();
    click(branch(b), { ctrlKey: true });
    expect(button('Force remove 3')).toBeEnabled();
  });

  it('removes repository by repository, and keeps what failed selected', async () => {
    remove().mockImplementation(async (_repo, path) => {
      if (path !== '/repos/a') throw new Error('contains modified files');
      return { worktrees: [] };
    });
    await show();
    click(branch(a));
    click(branch(b), { ctrlKey: true });
    click(branch(c), { ctrlKey: true });
    fireEvent.click(button('Remove 3'));
    await waitFor(() => expect(reload).toHaveBeenCalled());
    expect(remove().mock.calls).toEqual([
      ['r1', '/repos/a', false],
      ['r1', '/repos/b', false],
      ['r2', '/repos/c', false],
    ]);
    expect(confirmMock).toHaveBeenCalledWith(expect.objectContaining({ title: 'Remove Worktrees', variant: 'destructive' }));
    await waitFor(() => expect(selected()).toEqual(['branch-b', 'branch-c']));
    expect(button('Force remove 2')).toBeEnabled();
  });

  it('forces when asked, and removes nothing when not confirmed', async () => {
    await show();
    click(branch(a));
    click(branch(b), { ctrlKey: true });
    confirmMock.mockResolvedValueOnce(false);
    fireEvent.click(button('Force remove 2'));
    await waitFor(() => expect(button('Force remove 2')).toBeEnabled());
    expect(remove()).not.toHaveBeenCalled();
    expect(selected()).toEqual(['branch-a', 'branch-b']);
    fireEvent.click(button('Force remove 2'));
    await waitFor(() => expect(reload).toHaveBeenCalled());
    expect(remove().mock.calls.map((call) => call[2])).toEqual([true, true]);
    await waitFor(() => expect(bulk()).toBeNull());
  });

  it('drops a row that a session moves into, for good', async () => {
    const view = await show();
    click(branch(a));
    click(branch(b), { ctrlKey: true });
    click(branch(c), { ctrlKey: true });
    view.rerender(page(data([a, { ...b, session: busy.session }, c, busy])));
    expect(within(bulk()!).getByRole('heading').textContent).toBe('2 selected');
    expect(within(bulk()!).queryByText('branch-b')).toBeNull();
    view.rerender(page(data()));
    expect(within(bulk()!).getByRole('heading').textContent).toBe('2 selected');
  });

  it('wraps a long name in the pane instead of widening it, keeping it in the title', async () => {
    const name = 'x'.repeat(200);
    await show(data([parked('a', 'r1', { branch: name }), c]));
    click(row(name));
    click(branch(c), { ctrlKey: true });
    const shown = within(bulk()!).getByText(name);
    expect(shown).toHaveClass('line-clamp-3', 'break-all', 'min-w-0');
    expect(shown).not.toHaveClass('truncate');
    expect(shown).toHaveAttribute('title', name);
  });
});
