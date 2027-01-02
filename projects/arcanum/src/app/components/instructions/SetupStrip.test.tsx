import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { InstructionSetupRow } from '../../api/client';
import { SetupStrip } from './SetupStrip';

const mocks = vi.hoisted(() => ({ setup: vi.fn(), success: vi.fn(), error: vi.fn() }));
vi.mock('../../api/client', () => ({ api: { getInstructionsSetup: mocks.setup } }));
vi.mock('./SetupInstallDialog', () => ({
  SetupInstallDialog: (props: { open: boolean; onClose: (running: boolean) => void; onEnded: () => void; returnFocus: () => void }) => (
    <div data-testid="dialog" data-open={props.open}>
      <button type="button" onClick={() => props.onClose(true)}>Hide</button>
      <button type="button" onClick={() => props.onClose(false)}>Done</button>
      <button type="button" onClick={props.onEnded}>End</button>
      <button type="button" onClick={props.returnFocus}>Focus</button>
    </div>
  ),
}));
vi.mock('sonner', () => ({ toast: { success: mocks.success, error: mocks.error } }));

const rows: InstructionSetupRow[] = [
  { id: 'rung', name: 'rung', state: 'present', detail: '0.5.11', command: '', installable: false, tool: '' },
  {
    id: 'pueue',
    name: 'pueue',
    state: 'missing',
    detail: 'not found',
    command: 'cargo install --locked pueue',
    installable: false,
    tool: '',
  },
];

describe('SetupStrip', () => {
  afterEach(() => vi.resetAllMocks());

  it('lists each part, with a copy button only for the missing ones', async () => {
    mocks.setup.mockResolvedValue(rows);
    render(<SetupStrip checkedAt="a" />);

    expect(await screen.findByRole('heading', { name: 'Setup (1 of 2 in place)' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Installed' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: 'Missing' })).toBeInTheDocument();
    expect(screen.getByText('0.5.11')).toBeInTheDocument();
    expect(screen.getAllByRole('button')).toHaveLength(1);
  });

  it.each([
    { name: 'says so', write: () => Promise.resolve(), toast: mocks.success, want: 'Command copied' },
    { name: 'says why not', write: () => Promise.reject(new Error('denied')), toast: mocks.error, want: 'Copy failed: denied' },
  ])('copies the command and $name', async ({ write, toast, want }) => {
    const user = userEvent.setup();
    const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockImplementation(write);
    mocks.setup.mockResolvedValue(rows);
    render(<SetupStrip checkedAt="a" />);

    await user.click(await screen.findByRole('button', { name: 'Copy the command that installs pueue' }));

    expect(writeText).toHaveBeenCalledWith('cargo install --locked pueue');
    expect(toast).toHaveBeenCalledWith(want);
  });

  it('says why the setup could not be checked', async () => {
    mocks.setup.mockRejectedValue(new Error('no home'));
    render(<SetupStrip checkedAt="a" />);

    expect(await screen.findByText(/could not be checked: no home/)).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Setup' })).toBeInTheDocument();
  });

  it('checks again when the report is checked again', async () => {
    mocks.setup.mockResolvedValue(rows);
    const { rerender } = render(<SetupStrip checkedAt="a" />);
    await screen.findByRole('list');

    rerender(<SetupStrip checkedAt="b" />);

    expect(mocks.setup).toHaveBeenCalledTimes(2);
  });

  const installable: InstructionSetupRow = {
    id: 'rung-skill',
    name: 'rung skill',
    state: 'missing',
    detail: 'not installed for Claude',
    command: 'rung skill install --target claude',
    installable: true,
    tool: '',
  };

  it('offers Install in place of Copy, and keeps a running dialog mounted', async () => {
    const user = userEvent.setup();
    mocks.setup.mockResolvedValue([installable]);
    render(<SetupStrip checkedAt="a" />);
    const install = await screen.findByRole('button', { name: 'Install rung skill' });
    expect(screen.queryByRole('button', { name: /Copy/ })).not.toBeInTheDocument();

    await user.click(install);
    await user.click(screen.getByRole('button', { name: 'Hide' }));
    expect(screen.getByTestId('dialog')).toHaveAttribute('data-open', 'false');
    await user.click(install);
    expect(screen.getByTestId('dialog')).toHaveAttribute('data-open', 'true');
    await user.click(screen.getByRole('button', { name: 'Focus' }));
    expect(install).toHaveFocus();
    await user.click(screen.getByRole('button', { name: 'Done' }));
    expect(screen.queryByTestId('dialog')).not.toBeInTheDocument();
  });

  it('reads the rows and the report again when an install ends', async () => {
    const user = userEvent.setup();
    const onInstalled = vi.fn();
    mocks.setup.mockResolvedValueOnce([installable]).mockResolvedValue([{ ...installable, state: 'present', command: '' }]);
    render(<SetupStrip checkedAt="a" onInstalled={onInstalled} />);
    await user.click(await screen.findByRole('button', { name: 'Install rung skill' }));

    await user.click(screen.getByRole('button', { name: 'End' }));

    expect(await screen.findByRole('img', { name: 'Installed' })).toBeInTheDocument();
    expect(onInstalled).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('button', { name: 'Install rung skill' })).not.toBeInTheDocument();
    expect(screen.getByTestId('dialog')).toBeInTheDocument();
  });

  describe('for the active tool', () => {
    const part = (tool: InstructionSetupRow['tool'], state: InstructionSetupRow['state'] = 'missing'): InstructionSetupRow => ({
      ...installable,
      id: `${tool}-${state}`,
      tool,
      state,
    });
    const strip = async (setup: InstructionSetupRow[]) => {
      mocks.setup.mockResolvedValue(setup);
      const view = render(<SetupStrip checkedAt="a" activeTool="claude" />);
      await screen.findByRole('region', { name: 'Setup' });
      return view;
    };
    const line = () => screen.queryByRole('button', { name: /^Setup: / });

    it.each([
      { setup: [rows[0]], says: 'Setup: everything is in place · show' },
      { setup: [rows[0], part('copilot')], says: 'Setup: 1 optional part missing · show' },
      { setup: [part('copilot'), { ...part('copilot'), id: 'other' }], says: 'Setup: 2 optional parts missing · show' },
    ])('folds to "$says"', async ({ setup, says }) => {
      await strip(setup);
      expect(line()).toHaveTextContent(says);
      expect(screen.queryByRole('heading')).toBeNull();
      expect(screen.getByRole('list', { hidden: true })).toHaveClass('hidden');
    });

    it.each([
      { what: 'a part that it needs', setup: [part('claude')] },
      { what: 'a part that every tool needs', setup: [part('')] },
    ])('stays open without $what', async ({ setup }) => {
      await strip(setup);
      expect(line()).toBeNull();
      expect(screen.getByRole('heading', { name: 'Setup (0 of 1 in place)' })).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Hide the setup' })).toBeNull();
    });

    it('unfolds, and folds again', async () => {
      const user = userEvent.setup();
      await strip([rows[0], part('copilot')]);
      await user.click(line()!);
      expect(screen.getByRole('heading', { name: 'Setup (1 of 2 in place)' })).toBeInTheDocument();
      expect(screen.getByRole('list')).not.toHaveClass('hidden');
      await user.click(screen.getByRole('button', { name: 'Hide the setup' }));
      expect(line()).toBeInTheDocument();
    });

    it('does not fold over what was just installed', async () => {
      const { rerender } = await strip([part('claude')]);
      mocks.setup.mockResolvedValue([part('claude', 'present')]);
      rerender(<SetupStrip checkedAt="b" activeTool="claude" />);
      expect(await screen.findByRole('heading', { name: 'Setup (1 of 1 in place)' })).toBeInTheDocument();
      expect(line()).toBeNull();
      expect(screen.getByRole('button', { name: 'Hide the setup' })).toBeInTheDocument();
    });

    it('says of pueue when it starts, and has no button for it', async () => {
      await strip([{ ...rows[1], state: 'present', detail: '4.0.5, starts with the first job', command: '' }]);
      expect(screen.getByText('4.0.5, starts with the first job')).toBeInTheDocument();
      expect(within(screen.getByRole('list', { hidden: true })).queryByRole('button', { hidden: true })).toBeNull();
    });
  });
});
