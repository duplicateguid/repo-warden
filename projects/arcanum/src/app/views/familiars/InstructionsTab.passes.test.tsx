import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type InstructionProposal, type InstructionProposalDetail, type InstructionsReport } from '../../api/client';
import { passFixture, proposalFixture } from '../../components/instructions/passFixtures';
import type { ProposalActionName, ProposalDialogProps } from '../../components/instructions/ProposalDialog';
import { REVIEW_LABEL } from '../../components/instructions/Proposals';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { InstructionsTab, type InstructionsPaneProps } from './InstructionsTab';
import type { InstructionsState } from './useInstructions';
import { DRAFT_READY, UNDONE } from './useProposalFlow';

const toasts = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock('sonner', () => ({ toast: toasts }));
const dialog = vi.hoisted(() => ({ props: null as ProposalDialogProps | null }));
vi.mock('../../components/instructions/ProposalDialog', () => ({
  ProposalDialog: (props: ProposalDialogProps) => {
    dialog.props = props;
    return null;
  },
}));
vi.mock('../../components/instructions/SetupStrip', () => ({ SetupStrip: () => null }));

let pane: InstructionsPaneProps;
const Pane = (props: InstructionsPaneProps) => {
  pane = props;
  return null;
};
const Search = () => <span data-testid="search">{useLocation().search}</span>;
const url = () => screen.getByTestId('search').textContent;

const state = (): InstructionsState => ({
  data: FIXTURE_INSTRUCTIONS,
  loading: false,
  error: '',
  refreshing: false,
  reload: vi.fn(),
  refresh: vi.fn().mockResolvedValue(undefined),
});

const REPOS = [{ id: 'repo-kite', name: 'Kite' }];
/** The tab with more in its address, and what shows it with another report. */
const showState = async (search = '') => {
  const instructions = state();
  const page = (data: InstructionsReport) => (
    <MemoryRouter initialEntries={[`/familiars?tab=instructions${search}`]}>
      <InstructionsTab instructions={{ ...instructions, data }} repos={REPOS} Pane={Pane} />
      <Search />
    </MemoryRouter>
  );
  const view = await act(async () => render(page(FIXTURE_INSTRUCTIONS)));
  return { instructions, rerender: (data: InstructionsReport) => view.rerender(page(data)) };
};
const show = async (search?: string) => (await showState(search)).instructions;
const runAgain = (fields: Partial<InstructionProposal>) =>
  act(async () => dialog.props?.onRunAgain?.(proposalFixture(fields)));

describe('InstructionsTab proposals and passes', () => {
  const list = vi.spyOn(api, 'listInstructionProposals');
  const fix = vi.spyOn(api, 'fixInstructionFinding');
  const start = vi.spyOn(api, 'startInstructionPass');
  const undo = vi.spyOn(api, 'undoInstructionProposal');
  beforeEach(() => {
    vi.spyOn(api, 'getInstructionPass').mockResolvedValue({});
    list.mockReset().mockResolvedValue({ proposals: [proposalFixture({ fileId: 'file-go' })], undoLost: [], dropped: [], agentRepoIds: [] });
    fix.mockReset().mockResolvedValue({ proposalId: 'new' });
    toasts.success.mockReset();
    toasts.error.mockReset();
    undo.mockReset().mockResolvedValue(applied({ status: 'undone' }));
    start.mockReset().mockResolvedValue({ pass: passFixture() });
  });

  it('opens a listed proposal in the dialog, with its row selected', async () => {
    await show();
    fireEvent.click(screen.getByRole('button', { name: REVIEW_LABEL }));
    expect(url()).toBe('?tab=instructions&sel=file-go&proposal=prop-1');
    expect(dialog.props?.proposalId).toBe('prop-1');
    act(() => dialog.props?.onClose());
    expect(url()).toBe('?tab=instructions&sel=file-go');
  });

  it('clears a filter that hides the row of the proposal', async () => {
    await show('&kind=missing');
    fireEvent.click(screen.getByRole('button', { name: REVIEW_LABEL }));
    expect(url()).toBe('?tab=instructions&sel=file-go&proposal=prop-1');
  });

  it('opens the preview a fix makes, which the list is not read for', async () => {
    await show();
    await act(() => pane.actions.fix('finding-missing', 'remove'));
    expect(fix).toHaveBeenCalledWith('finding-missing', 'remove');
    expect(url()).toBe('?tab=instructions&sel=repo-kite&proposal=new');
    expect(list).toHaveBeenCalledTimes(1);
  });

  const applied = (fields: Partial<InstructionProposalDetail> = {}): InstructionProposalDetail => ({
    ...proposalFixture({ status: 'applied', undoable: true }),
    changes: [],
    stale: false,
    problem: '',
    ...fields,
  });
  const done = (action: ProposalActionName, after?: InstructionProposalDetail) =>
    act(async () => dialog.props?.onDone?.(action, 'prop-1', after));
  const pressInToast = () =>
    act(async () => {
      const options = toasts.success.mock.lastCall?.[1] as { action: { onClick: () => void } };
      options.action.onClick();
    });

  it.each([
    { repoId: '', where: 'your files' },
    { repoId: 'repo-kite', where: 'Kite' },
  ])('closes an applied proposal to $where, and can undo it from the toast', async ({ repoId, where }) => {
    const instructions = await show('&proposal=prop-1');
    await done('apply', applied({ repoId }));
    expect(url()).toBe('?tab=instructions');
    expect(toasts.success).toHaveBeenCalledWith(`Applied to ${where}`, expect.objectContaining({ action: expect.objectContaining({ label: 'Undo' }) }));
    await pressInToast();
    expect(undo).toHaveBeenCalledWith('prop-1');
    expect(toasts.success).toHaveBeenLastCalledWith(UNDONE);
    expect(instructions.refresh).toHaveBeenCalledOnce();
  });

  it('keeps one open that stopped half-way', async () => {
    await show('&proposal=prop-1');
    await done('apply', applied({ status: 'unfinished' }));
    expect(url()).toBe('?tab=instructions&proposal=prop-1');
    expect(toasts.success).not.toHaveBeenCalled();
  });

  it.each([
    { action: 'undo', says: [[UNDONE]] },
    { action: 'discard', says: [] },
  ] as const)('closes after $action', async ({ action, says }) => {
    await show('&proposal=prop-1');
    await done(action);
    expect(url()).toBe('?tab=instructions');
    expect(toasts.success.mock.calls).toEqual(says);
  });

  it('undoes from the history, and says why it could not', async () => {
    list.mockResolvedValue({ proposals: [applied()], undoLost: [], dropped: [], agentRepoIds: [] });
    undo.mockRejectedValue(new Error('the file changed'));
    const instructions = await show();
    fireEvent.click(screen.getByRole('button', { name: /History/ }));
    await act(async () => void fireEvent.click(screen.getByRole('button', { name: 'Undo' })));
    expect(undo).toHaveBeenCalledWith('prop-1');
    expect(toasts.error).toHaveBeenCalledWith('the file changed');
    expect(instructions.refresh).toHaveBeenCalledOnce();
    expect(list).toHaveBeenCalledTimes(2);
  });

  it.each([
    { action: 'apply', refreshes: 1 },
    { action: 'undo', refreshes: 1 },
    { action: 'discard', refreshes: 0 },
  ] as const)('after $action reads the list, and the report $refreshes times', async ({ action, refreshes }) => {
    const instructions = await show();
    await act(async () => dialog.props?.onChanged?.(action));
    expect(instructions.refresh).toHaveBeenCalledTimes(refreshes);
    expect(list).toHaveBeenCalledTimes(2);
  });

  it('runs a stale pass or fix again', async () => {
    await show();
    await runAgain({ pass: 'tighten' });
    expect(start).toHaveBeenCalledWith('main');
    await runAgain({ pass: 'migrate' });
    expect(fix).toHaveBeenCalledWith('f1', 'migrate');
    await runAgain({ pass: 'remove' });
    expect(url()).toBe('?tab=instructions&proposal=new');
  });

  it('refreshes the report when a pass ends', async () => {
    const instructions = await show();
    await act(() => pane.actions.pass.start('main'));
    vi.mocked(api.getInstructionPass).mockResolvedValue({ pass: passFixture({ status: 'succeeded' }) });
    await act(async () => void window.dispatchEvent(new Event('focus')));
    expect(instructions.refresh).toHaveBeenCalledOnce();
  });

  it('says that a draft is ready, and opens it from there', async () => {
    await show();
    await act(() => pane.actions.pass.start('file-go'));
    const pass = passFixture({ status: 'succeeded', fileId: 'file-go', proposalId: 'draft' });
    vi.mocked(api.getInstructionPass).mockResolvedValue({ pass });
    await act(async () => void window.dispatchEvent(new Event('focus')));
    expect(toasts.success).toHaveBeenCalledWith(DRAFT_READY, expect.objectContaining({ action: expect.objectContaining({ label: REVIEW_LABEL }) }));
    await pressInToast();
    expect(url()).toBe('?tab=instructions&sel=file-go&proposal=draft');
  });

  it('says why one could not be made again', async () => {
    start.mockRejectedValue(new Error('the file is gone'));
    await show('&proposal=prop-1');
    await runAgain({ pass: 'tighten' });
    expect(url()).toBe('?tab=instructions');
    expect(toasts.error).toHaveBeenCalledWith('the file is gone');
  });

  it('lists again when the report was made again', async () => {
    const { rerender } = await showState();
    await act(async () => rerender({ ...FIXTURE_INSTRUCTIONS, checkedAt: '2026-01-02T04:00:00Z' }));
    expect(list).toHaveBeenCalledTimes(2);
  });
});
