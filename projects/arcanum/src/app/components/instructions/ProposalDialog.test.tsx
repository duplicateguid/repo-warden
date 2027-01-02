import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type InstructionProposalChange, type InstructionProposalDetail } from '../../api/client';
import { usePageEscape } from '../../hooks/useEscapeToHome';
import { InstructionsTab } from '../../views/familiars/InstructionsTab';
import { AGENT_AT_WORK_REASON } from './agentAtWork';
import { MORE_RISKS, NO_DIFF } from './FileDiff';
import {
  APPROVE_LABEL,
  CLOSE_PROPOSAL_LABEL,
  DISCARD_LABEL,
  LOADING_PROPOSAL,
  NO_UNDO_NOTE,
  PARTLY_UNDONE_NOTE,
  ProposalDialog,
  RUN_AGAIN_LABEL,
  STALE_NOTE,
  UNDO_LABEL,
  UNREAD_TITLE,
} from './ProposalDialog';
import { TABLE_REPORT, TABLE_REPOS } from './tableFixture';

const mocks = vi.hoisted(() => ({ get: vi.fn(), apply: vi.fn(), discard: vi.fn(), undo: vi.fn() }));
vi.mock('../../api/client', async (load) => {
  const actual = await load<typeof import('../../api/client')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      getInstructionProposal: mocks.get,
      applyInstructionProposal: mocks.apply,
      discardInstructionProposal: mocks.discard,
      undoInstructionProposal: mocks.undo,
    },
  };
});

const DIFF = '--- a/CLAUDE.md\n+++ b/CLAUDE.md\n@@ -1,2 +1,2 @@\n # Title\n---old\n+new\n\\ No newline at end of file\n';

const change = (fields: Partial<InstructionProposalChange> = {}): InstructionProposalChange => ({
  path: '~/kite/CLAUDE.md',
  action: 'change',
  realPath: '',
  realRepoId: '',
  diff: DIFF,
  risks: [],
  risksCut: false,
  copyPath: '',
  problem: '',
  ...fields,
});

const proposal = (fields: Partial<InstructionProposalDetail> = {}): InstructionProposalDetail => ({
  id: 'p1',
  status: 'open',
  createdAt: new Date().toISOString(),
  changedAt: new Date().toISOString(),
  findingId: 'w1',
  fileId: 'main',
  repoId: 'kite',
  realRepoId: '',
  reason: 'Says the same in fewer words.',
  pass: 'tighten',
  tool: 'claude',
  files: [],
  undoable: false,
  stale: false,
  problem: '',
  changes: [change()],
  ...fields,
});

const handlers = { onClose: vi.fn(), onChanged: vi.fn(), onDone: vi.fn(), onRunAgain: vi.fn() };
const show = (id: string | null = 'p1') =>
  render(<ProposalDialog proposalId={id} findings={TABLE_REPORT.findings} repos={TABLE_REPOS} {...handlers} />);
const ready = async (data: Partial<InstructionProposalDetail> = {}) => {
  mocks.get.mockResolvedValue(proposal(data));
  show();
  await screen.findByText(/Says the same/);
  return screen.getByRole('dialog');
};
const button = (name: string) => screen.queryByRole('button', { name });

beforeEach(() => mocks.get.mockResolvedValue(proposal()));
afterEach(() => vi.resetAllMocks());

describe('ProposalDialog', () => {
  it('is closed while no proposal is named', () => {
    show(null);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(mocks.get).not.toHaveBeenCalled();
  });

  it('shows the reason, who made it and the diff of each file', async () => {
    mocks.get.mockResolvedValue(proposal());
    show();
    expect(screen.getByRole('dialog', { name: UNREAD_TITLE })).toHaveTextContent(LOADING_PROPOSAL);
    await screen.findByText(/Says the same/);
    const dialog = screen.getByRole('dialog', { name: 'Proposed change in Kite' });
    expect(dialog).toHaveTextContent('Drafted by Claude just now · Shorten · for the finding “Weight” · nothing is written until you approve');
    expect(dialog).toHaveTextContent('leaves them uncommitted');
    const file = within(dialog).getByRole('region', { name: '~/kite/CLAUDE.md' });
    expect(file).toHaveTextContent('+1 −1');
    // A removed line that starts with "--" is a line, not a header.
    expect(file.querySelector('[data-kind="removed"]')).toHaveTextContent('---old');
    expect(file).not.toHaveTextContent('+++ b/');
    expect(file).toHaveTextContent('No newline at end of file');
  });

  it('names a change by Arcanum to the user files', async () => {
    const dialog = await ready({ repoId: '', tool: '', findingId: '' });
    expect(dialog).toHaveAccessibleName('Proposed change to your files');
    expect(dialog).toHaveTextContent('Made by Arcanum');
    expect(dialog).not.toHaveTextContent('for the finding');
    expect(dialog).toHaveTextContent('Approving writes the files in place.');
  });

  it('writes out characters that are not seen', async () => {
    const diff = '@@ -0,0 +1 @@\n+a‮b​c﻿d\re\tf\n';
    const dialog = await ready({ changes: [change({ diff, path: '~/x‏.md' })] });
    for (const code of ['U+202E', 'U+200B', 'U+FEFF', 'U+000D', 'U+200F']) expect(dialog).toHaveTextContent(code);
    expect(dialog).not.toHaveTextContent('U+0009');
    expect(dialog.textContent).not.toMatch(/[‮​﻿‏]/);
  });

  it.each([
    { name: 'a new file', fields: { action: 'create' as const, diff: '@@ -0,0 +1 @@\n+@AGENTS.md\n' }, has: ['new file · 1 line'] },
    { name: 'two new lines', fields: { action: 'create' as const, diff: '@@ -0,0 +1,2 @@\n+a\n+b\n' }, has: ['new file · 2 lines'] },
    { name: 'a removal', fields: { action: 'remove' as const }, has: ['removed'] },
    { name: 'no diff', fields: { diff: '' }, has: [NO_DIFF] },
    {
      name: 'a link into a repository',
      fields: { realPath: '~/dots/CLAUDE.md', realRepoId: 'anvil' },
      has: ['really changes is ~/dots/CLAUDE.md', 'repository Anvil'],
    },
    { name: 'a link elsewhere', fields: { realPath: '~/.claude/x.md' }, has: ['~/.claude/x.md.'] },
    {
      name: 'a risk and a problem',
      fields: { risks: [{ line: 3, what: 'a GitHub token' }], risksCut: true, problem: 'not writable', copyPath: '~/copies/1' },
      has: ['line 3 of the new text looks like it holds a GitHub token', MORE_RISKS, 'not writable', 'kept at ~/copies/1'],
    },
  ])('shows $name', async ({ fields, has }) => {
    const dialog = await ready({ changes: [change(fields)] });
    has.forEach((text) => expect(dialog).toHaveTextContent(text));
  });

  it('applies and shows what can be undone', async () => {
    mocks.apply.mockResolvedValue(proposal({ status: 'applied', undoable: true, changes: [change({ copyPath: '~/copies/1' })] }));
    await ready();
    fireEvent.click(button(APPROVE_LABEL)!);
    expect(await screen.findByRole('button', { name: UNDO_LABEL })).toBeEnabled();
    expect(mocks.apply).toHaveBeenCalledWith('p1');
    expect(handlers.onChanged).toHaveBeenCalledWith('apply');
    expect(button(APPROVE_LABEL)).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'Applied change in Kite' })).toHaveTextContent('~/copies/1');

    mocks.undo.mockResolvedValue(proposal({ status: 'undone' }));
    fireEvent.click(button(UNDO_LABEL)!);
    await waitFor(() => expect(button(UNDO_LABEL)).not.toBeInTheDocument());
    expect(screen.getByRole('dialog')).toHaveTextContent('undone');
    expect(handlers.onChanged).toHaveBeenLastCalledWith('undo');
  });

  it('discards', async () => {
    mocks.discard.mockResolvedValue(proposal({ status: 'discarded' }));
    await ready();
    fireEvent.click(button(DISCARD_LABEL)!);
    await waitFor(() => expect(button(DISCARD_LABEL)).not.toBeInTheDocument());
    expect(handlers.onChanged).toHaveBeenCalledWith('discard');
  });

  it('says why an action failed, and reads the proposal again', async () => {
    await ready();
    mocks.apply.mockRejectedValue(new Error('the disk is full'));
    fireEvent.click(button(APPROVE_LABEL)!);
    expect(await screen.findByText('the disk is full')).toBeInTheDocument();
    expect(mocks.get).toHaveBeenCalledTimes(2);
    expect(button(APPROVE_LABEL)).toBeEnabled();
    expect(handlers.onChanged).toHaveBeenCalledWith('apply');
    expect(handlers.onDone).not.toHaveBeenCalled();
  });

  it('says once that it went out of date, without the reason of the refusal', async () => {
    await ready();
    mocks.apply.mockRejectedValue(new Error('changed since then'));
    mocks.get.mockResolvedValue(proposal({ stale: true, problem: 'CLAUDE.md changed' }));
    fireEvent.click(button(APPROVE_LABEL)!);
    expect(await screen.findByText(STALE_NOTE)).toBeInTheDocument();
    expect(screen.getAllByRole('alert')).toHaveLength(1);
  });

  it('shows one that was deleted while it was open as out of date', async () => {
    await ready();
    mocks.get.mockRejectedValue(new ApiError(404, 'proposal not found'));
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(await screen.findByText(STALE_NOTE)).toBeInTheDocument();
    expect(button(RUN_AGAIN_LABEL)).toBeEnabled();
  });

  it('takes no second action while one is under way', async () => {
    mocks.apply.mockReturnValue(new Promise(() => undefined));
    await ready();
    fireEvent.click(button(APPROVE_LABEL)!);
    expect(button(APPROVE_LABEL)).toBeDisabled();
    expect(button(DISCARD_LABEL)).toBeDisabled();
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(mocks.get).toHaveBeenCalledTimes(1);
  });

  it('reads again on return to the window', async () => {
    await ready();
    mocks.get.mockResolvedValue(proposal({ stale: true }));
    act(() => void window.dispatchEvent(new Event('focus')));
    expect(await screen.findByText(STALE_NOTE)).toBeInTheDocument();
  });

  it('offers to make a stale proposal again, and not to approve it or read its diff', async () => {
    const stale = { stale: true, problem: 'CLAUDE.md changed' };
    await ready(stale);
    expect(button(APPROVE_LABEL)).not.toBeInTheDocument();
    expect(button(DISCARD_LABEL)).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: '~/kite/CLAUDE.md' })).toBeNull();
    fireEvent.click(button(RUN_AGAIN_LABEL)!);
    expect(handlers.onRunAgain).toHaveBeenCalledWith(expect.objectContaining(stale));
  });

  it('leaves the run again button out without a way to run it', async () => {
    mocks.get.mockResolvedValue(proposal({ stale: true }));
    render(<ProposalDialog proposalId="p1" findings={[]} onClose={vi.fn()} />);
    await screen.findByText(STALE_NOTE);
    expect(button(RUN_AGAIN_LABEL)).not.toBeInTheDocument();
  });

  it('says of an applied one that it can no longer be undone', async () => {
    const dialog = await ready({ status: 'applied', stale: true, problem: 'edited' });
    expect(dialog).toHaveTextContent(NO_UNDO_NOTE);
    expect(dialog).not.toHaveTextContent(STALE_NOTE);
    expect(button(UNDO_LABEL)).not.toBeInTheDocument();
  });

  it('offers Undo and Discard for an unfinished one, also with a problem', async () => {
    const dialog = await ready({ status: 'unfinished', problem: 'edited' });
    expect(button(UNDO_LABEL)).toBeEnabled();
    expect(button(DISCARD_LABEL)).toBeEnabled();
    expect(dialog).toHaveTextContent(PARTLY_UNDONE_NOTE);
    expect(dialog).toHaveTextContent('edited');
  });

  it('words an applied fix as done', async () => {
    mocks.get.mockResolvedValue(proposal({ status: 'applied', pass: 'remove', tool: '', reason: 'Removes a.md.' }));
    show();
    expect(await screen.findByText('Removed a.md.')).toBeInTheDocument();
    const dialog = screen.getByRole('dialog', { name: 'Applied change in Kite' });
    expect(dialog).toHaveTextContent('Made by Arcanum just now · Remove · for the finding “Weight” · applied');
    expect(dialog).not.toHaveTextContent('Approving writes');
  });

  it.each([
    { status: 'open', off: [APPROVE_LABEL], on: [DISCARD_LABEL] },
    { status: 'applied', off: [UNDO_LABEL], on: [] },
    { status: 'unfinished', off: [UNDO_LABEL], on: [DISCARD_LABEL] },
  ] as const)('writes nothing of an $status one while an agent works there', async ({ status, off, on }) => {
    mocks.get.mockResolvedValue(proposal({ status, undoable: status === 'applied' }));
    render(<ProposalDialog proposalId="p1" findings={[]} agentRepoIds={['kite']} onClose={vi.fn()} />);
    expect(await screen.findByText(AGENT_AT_WORK_REASON)).toBeInTheDocument();
    off.forEach((label) => expect(button(label)).toBeDisabled());
    on.forEach((label) => expect(button(label)).toBeEnabled());
  });

  it.each([
    { what: 'the preview of a fix', fields: { pass: 'remove' }, deleted: true },
    { what: 'a draft', fields: { pass: 'tighten' }, deleted: false },
    { what: 'an applied fix', fields: { pass: 'remove', status: 'applied' }, deleted: false },
  ] as const)('on close deletes $what: $deleted', async ({ fields, deleted }) => {
    mocks.discard.mockResolvedValue(undefined);
    mocks.get.mockResolvedValue(proposal(fields));
    const { rerender } = show();
    await screen.findByText(/Says the same/);
    expect(mocks.discard).not.toHaveBeenCalled();
    rerender(<ProposalDialog proposalId={null} findings={[]} {...handlers} />);
    expect(mocks.discard.mock.calls).toEqual(deleted ? [['p1']] : []);
  });

  it('says why a proposal cannot be read', async () => {
    mocks.get.mockRejectedValue(new Error('proposal not found'));
    show();
    expect(await screen.findByRole('alert')).toHaveTextContent('proposal not found');
    expect(button(APPROVE_LABEL)).not.toBeInTheDocument();
  });

  it('closes on the x button', async () => {
    await ready();
    // By title: jsdom applies no CSS, so the primitive's hidden button is there too.
    fireEvent.click(screen.getByTitle(CLOSE_PROPOSAL_LABEL));
    expect(handlers.onClose).toHaveBeenCalledOnce();
  });
});

describe('ProposalDialog on the tab', () => {
  const escaped = vi.fn();
  const refresh = vi.fn();
  const Page = () => {
    usePageEscape(true, escaped);
    const instructions = { data: TABLE_REPORT, loading: false, error: '', refreshing: false, reload: vi.fn(), refresh };
    return <InstructionsTab instructions={instructions} repos={TABLE_REPOS} />;
  };
  const Search = () => <span data-testid="search">{useLocation().search}</span>;
  const showPage = () =>
    render(
      <MemoryRouter initialEntries={['/familiars?tab=instructions&proposal=p1']}>
        <button type="button" data-proposal="p1">
          row
        </button>
        <Page />
        <Search />
      </MemoryRouter>,
    );

  it('refreshes the report after apply', async () => {
    mocks.apply.mockResolvedValue(proposal({ status: 'applied' }));
    showPage();
    fireEvent.click(await screen.findByRole('button', { name: APPROVE_LABEL }));
    await waitFor(() => expect(refresh).toHaveBeenCalledOnce());
  });

  it('does not refresh after discard', async () => {
    mocks.discard.mockResolvedValue(proposal({ status: 'discarded' }));
    showPage();
    fireEvent.click(await screen.findByRole('button', { name: DISCARD_LABEL }));
    await waitFor(() => expect(screen.queryByRole('button', { name: DISCARD_LABEL })).not.toBeInTheDocument());
    expect(refresh).not.toHaveBeenCalled();
  });

  it('closes on Escape, clears the address and focuses the row', async () => {
    showPage();
    await screen.findByText(/Says the same/);
    fireEvent.keyDown(document.activeElement!, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(screen.getByRole('button', { name: 'row' })).toHaveFocus());
    expect(escaped).not.toHaveBeenCalled();
    expect(screen.getByTestId('search')).not.toHaveTextContent('proposal=');
  });
});
