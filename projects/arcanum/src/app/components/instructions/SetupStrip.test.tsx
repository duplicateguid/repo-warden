import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { InstructionSetupRow } from '../../api/client';
import { SetupStrip } from './SetupStrip';

const mocks = vi.hoisted(() => ({ setup: vi.fn(), success: vi.fn(), error: vi.fn() }));
vi.mock('../../api/client', () => ({ api: { getInstructionsSetup: mocks.setup } }));
vi.mock('sonner', () => ({ toast: { success: mocks.success, error: mocks.error } }));

const rows: InstructionSetupRow[] = [
  { id: 'rung', name: 'rung', state: 'present', detail: '0.5.11', command: '', installable: false },
  {
    id: 'pueue',
    name: 'pueue',
    state: 'missing',
    detail: 'not found',
    command: 'cargo install --locked pueue',
    installable: false,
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
});
