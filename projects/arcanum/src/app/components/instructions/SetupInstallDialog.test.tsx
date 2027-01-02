import { act, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { InstructionSetupInstall, InstructionSetupPreview, InstructionSetupRow } from '../../api/client';
import {
  CANCEL_INSTALL_LABEL,
  DRY_RUN_NOTE,
  INSTALL_LABEL,
  PREVIEW_LABEL,
  PREVIEW_NOTE,
  SetupInstallDialog,
} from './SetupInstallDialog';
import { STATUS_POLL_MS } from './useSetupInstall';

const mocks = vi.hoisted(() => ({ preview: vi.fn(), install: vi.fn(), status: vi.fn(), cancel: vi.fn() }));
vi.mock('../../api/client', () => ({
  api: {
    previewInstructionSetup: mocks.preview,
    installInstructionSetup: mocks.install,
    getInstructionSetupStatus: mocks.status,
    cancelInstructionSetup: mocks.cancel,
  },
}));

const playbook: InstructionSetupRow = {
  id: 'playbook',
  name: 'agentic-dev playbook',
  state: 'missing',
  detail: 'not installed',
  command: "python3 '/code/agentic-dev/playbook/install.py'",
  installable: true,
  tool: '',
};
const preview: InstructionSetupPreview = {
  id: 'playbook',
  commands: ['python3 /code/agentic-dev/playbook/install.py'],
  script: '/code/agentic-dev/playbook/install.py',
  output: ['would link 5 rules'],
  error: '',
};
const state = (name: InstructionSetupInstall['state'], extra: Partial<InstructionSetupInstall> = {}) => ({
  id: 'playbook',
  state: name,
  output: [],
  error: '',
  ...extra,
});

const onClose = vi.fn();
const onEnded = vi.fn();

async function flush(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

async function show(row = playbook) {
  render(<SetupInstallDialog row={row} open onClose={onClose} onEnded={onEnded} returnFocus={() => {}} />);
  await flush();
}

async function press(name: string) {
  fireEvent.click(screen.getByRole('button', { name }));
  await flush();
}

describe('SetupInstallDialog', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    mocks.status.mockResolvedValue(state('idle'));
    mocks.preview.mockResolvedValue(preview);
    mocks.install.mockResolvedValue(state('running'));
    mocks.cancel.mockResolvedValue(state('running'));
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.resetAllMocks();
  });

  it.each([
    { row: playbook, note: DRY_RUN_NOTE },
    { row: { ...playbook, id: 'rung-skill', command: 'rung skill install --target claude' }, note: PREVIEW_NOTE },
  ])('shows the command of $row.id before anything is run', async ({ row, note }) => {
    await show(row);

    expect(screen.getByLabelText('Command')).toHaveTextContent(row.command);
    expect(screen.getByText(note)).toBeInTheDocument();
    expect(mocks.preview).not.toHaveBeenCalled();
  });

  it('shows the dry run and the script, then the output until the install ends', async () => {
    await show();
    await press(PREVIEW_LABEL);
    expect(screen.getByLabelText('Script')).toHaveTextContent(preview.script);
    expect(screen.getByLabelText('Dry run output')).toHaveTextContent('would link 5 rules');

    await press(INSTALL_LABEL);
    expect(screen.getByRole('status')).toHaveTextContent('Installing…');
    mocks.status.mockResolvedValue(state('succeeded', { output: ['linked'] }));
    await flush(STATUS_POLL_MS);

    expect(screen.getByRole('status')).toHaveTextContent('Installed');
    expect(screen.getByLabelText('Output')).toHaveTextContent('linked');
    expect(onEnded).toHaveBeenCalledTimes(1);
    const polls = mocks.status.mock.calls.length;
    await flush(STATUS_POLL_MS * 3);
    expect(mocks.status).toHaveBeenCalledTimes(polls);
  });

  it.each([
    { name: 'failed', end: state('failed', { error: 'exit 1' }), want: 'The install failed', why: 'exit 1' },
    { name: 'cancelled', end: state('stopped', { error: 'cancelled by user' }), want: 'The install was stopped', why: 'cancelled by user' },
  ])('says that an install $name', async ({ end, want, why }) => {
    await show();
    await press(PREVIEW_LABEL);
    await press(INSTALL_LABEL);
    await press(CANCEL_INSTALL_LABEL);
    expect(mocks.cancel).toHaveBeenCalledWith('playbook');

    mocks.status.mockResolvedValue(end);
    await flush(STATUS_POLL_MS);

    expect(screen.getByRole('status')).toHaveTextContent(want);
    expect(screen.getByRole('alert')).toHaveTextContent(why);
    expect(screen.queryByRole('button', { name: CANCEL_INSTALL_LABEL })).not.toBeInTheDocument();
    expect(onEnded).toHaveBeenCalledTimes(1);
  });

  it('keeps following when a status read or a cancel fails', async () => {
    mocks.cancel.mockRejectedValue(new Error('nothing to cancel'));
    await show();
    await press(PREVIEW_LABEL);
    await press(INSTALL_LABEL);
    await press(CANCEL_INSTALL_LABEL);
    expect(screen.getByRole('alert')).toHaveTextContent('nothing to cancel');

    mocks.status.mockRejectedValueOnce(new Error('offline')).mockResolvedValue(state('succeeded'));
    await flush(STATUS_POLL_MS);
    expect(screen.getByRole('alert')).toHaveTextContent('offline');
    await flush(STATUS_POLL_MS);

    expect(screen.getByRole('status')).toHaveTextContent('Installed');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('offers no install when the preview says it cannot be done', async () => {
    mocks.preview.mockResolvedValue({ ...preview, error: 'python3 not found' });
    await show();
    await press(PREVIEW_LABEL);

    expect(screen.getByRole('alert')).toHaveTextContent('python3 not found');
    expect(screen.queryByRole('button', { name: INSTALL_LABEL })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: PREVIEW_LABEL })).toBeInTheDocument();
  });

  it.each([
    { name: 'preview', failing: mocks.preview },
    { name: 'install', failing: mocks.install },
  ])('goes back to the command when the $name is refused', async ({ name, failing }) => {
    failing.mockRejectedValue(new Error('preview this install again'));
    await show();
    await press(PREVIEW_LABEL);
    if (name === 'install') await press(INSTALL_LABEL);

    expect(screen.getByRole('alert')).toHaveTextContent('preview this install again');
    expect(screen.getByLabelText('Command')).toBeInTheDocument();
  });

  it('shows an install that runs already', async () => {
    mocks.status.mockResolvedValue(state('running', { output: ['halfway'] }));
    await show();

    expect(screen.getByLabelText('Output')).toHaveTextContent('halfway');
    await press('Close');
    expect(onClose).toHaveBeenCalledWith(true);
  });

  it('starts at the command when the status cannot be read', async () => {
    mocks.status.mockRejectedValue(new Error('offline'));
    await show();

    expect(screen.getByRole('button', { name: PREVIEW_LABEL })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(onClose).toHaveBeenCalledWith(false);
  });
});
