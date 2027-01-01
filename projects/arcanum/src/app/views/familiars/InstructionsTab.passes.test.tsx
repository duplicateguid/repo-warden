import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api, type InstructionProposal } from '../../api/client';
import { passFixture, proposalFixture } from '../../components/instructions/passFixtures';
import type { ProposalDialogProps } from '../../components/instructions/ProposalDialog';
import { FIXTURE_INSTRUCTIONS } from '../../skins/fixtureInstructions';
import { InstructionsTab, type InstructionsPaneProps } from './InstructionsTab';
import type { InstructionsState } from './useInstructions';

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

const show = async () => {
  const instructions = state();
  await act(async () => {
    render(
      <MemoryRouter initialEntries={['/familiars?tab=instructions']}>
        <InstructionsTab instructions={instructions} Pane={Pane} />
        <Search />
      </MemoryRouter>,
    );
  });
  return instructions;
};
const runAgain = (fields: Partial<InstructionProposal>) =>
  act(async () => dialog.props?.onRunAgain?.(proposalFixture(fields)));

describe('InstructionsTab proposals and passes', () => {
  const list = vi.spyOn(api, 'listInstructionProposals');
  const fix = vi.spyOn(api, 'fixInstructionFinding');
  const start = vi.spyOn(api, 'startInstructionPass');
  beforeEach(() => {
    vi.spyOn(api, 'getInstructionPass').mockResolvedValue({});
    list.mockReset().mockResolvedValue({ proposals: [proposalFixture()], undoLost: [], dropped: [], agentRepoIds: [] });
    fix.mockReset().mockResolvedValue({ proposalId: 'new' });
    start.mockReset().mockResolvedValue({ pass: passFixture() });
  });

  // deferred: instructions-ux
  it.skip('opens a listed proposal in the dialog', async () => {
    await show();
    fireEvent.click(screen.getByRole('button', { name: 'Review' }));
    expect(url()).toBe('?tab=instructions&proposal=prop-1');
    expect(dialog.props?.proposalId).toBe('prop-1');
    act(() => dialog.props?.onClose());
    expect(url()).toBe('?tab=instructions');
  });

  // deferred: instructions-ux
  it.skip('opens the proposal a fix makes, and lists again', async () => {
    await show();
    await act(() => pane.actions.fix('f1', 'remove'));
    expect(url()).toBe('?tab=instructions&proposal=new');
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
});
