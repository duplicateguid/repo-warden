import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Session } from '../../api/client';
import { OpenSessionButton, RowActionButton, TERMINAL_ACTION } from './RowActionButton';

const TARGET = 'feat/kite';

describe('RowActionButton', () => {
  it('shows an icon action as its icon alone, with the label as name and tooltip', () => {
    const onClick = vi.fn();
    render(<RowActionButton {...TERMINAL_ACTION} target={TARGET} onClick={onClick} />);
    const button = screen.getByRole('button', { name: `Open terminal: ${TARGET}` });
    expect(button).toHaveAttribute('title', 'Open terminal');
    expect(button).toHaveTextContent('');
    expect(button.querySelector('svg')).toHaveAttribute('aria-hidden', 'true');
    fireEvent.click(button);
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('shows any other action as text, and can be disabled', () => {
    render(<RowActionButton label="Remove" accent="red" target={TARGET} onClick={vi.fn()} disabled />);
    const button = screen.getByRole('button', { name: `Remove: ${TARGET}` });
    expect(button).toHaveTextContent('Remove');
    expect(button).not.toHaveAttribute('title');
    expect(button).toBeDisabled();
  });
});

describe('OpenSessionButton', () => {
  const session: Session = {
    id: 's-1', name: 'Draft', cwd: '/srv/demo', status: 'idle', statusSince: '', startedAt: '', origin: 'claude-cli',
  };

  it('links to the desktop app for a session it runs', () => {
    const onOpen = vi.fn();
    render(<OpenSessionButton session={{ ...session, hostSessionId: 'local_a-1' }} target={TARGET} onOpen={onOpen} />);
    const link = screen.getByRole('link', { name: `Open: ${TARGET}` });
    expect(link).toHaveAttribute('href', 'claude://code/continue?session=local_a-1');
    expect(link).toHaveAttribute('title', 'Open in the Claude app');
    expect(link).toHaveTextContent('Open');
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });

  it('keeps an id inside the one query value', () => {
    render(<OpenSessionButton session={{ ...session, hostSessionId: 'x&source=y#z' }} target={TARGET} onOpen={vi.fn()} />);
    expect(screen.getByRole('link')).toHaveAttribute('href', 'claude://code/continue?session=x%26source%3Dy%23z');
  });

  it('is a button for a terminal session', () => {
    const onOpen = vi.fn();
    render(<OpenSessionButton session={session} target={TARGET} onOpen={onOpen} />);
    const button = screen.getByRole('button', { name: `Open: ${TARGET}` });
    expect(button).toHaveAttribute('title', 'Show where it is running');
    fireEvent.click(button);
    expect(onOpen).toHaveBeenCalledOnce();
  });
});
