import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { HostedTerminal } from '../XTerminal';
import type { AgentSession } from './agentSession';
import { AgentTerminal, ENDS_WITH_PAGE_NOTICE, RECONNECTING_TEXT, TAKE_BACK_LABEL } from './AgentTerminal';
import { agentControl, agentSessionFixture } from './passFixtures';

interface TerminalProps {
  socketPath: string;
  onEnd: () => void;
  hosted?: HostedTerminal;
}
const terminal = vi.hoisted(() => ({ props: undefined as TerminalProps | undefined, mounts: 0 }));
vi.mock('../XTerminal', async () => {
  const { useEffect } = await import('react');
  return {
    default: (props: TerminalProps) => {
      terminal.props = props;
      useEffect(() => {
        terminal.mounts += 1;
      }, []);
      return <div data-testid="xterm">{props.socketPath}</div>;
    },
  };
});

const REPOS = [{ id: 'kite', name: 'golem-plugins' }];
const inJob = (fields: Partial<AgentSession> = {}) => agentSessionFixture({ jobId: 'job-1', ...fields });

const show = async (session: AgentSession | null) => {
  const agent = { ...agentControl(session), open: vi.fn(), takeBack: vi.fn(), resume: vi.fn() };
  const page = (shown: AgentSession | null) => <AgentTerminal agent={{ ...agent, session: shown }} repos={REPOS} />;
  const view = await act(async () => render(page(session)));
  return { ...agent, showNext: (next: AgentSession | null) => act(async () => view.rerender(page(next))) };
};
const region = () => screen.getByRole('region', { name: 'Agent terminal' });
const button = (name: string) => screen.getByRole('button', { name });
const buttons = () => screen.getAllByRole('button').map(({ textContent }) => textContent);

describe('AgentTerminal', () => {
  beforeEach(() => {
    terminal.props = undefined;
    terminal.mounts = 0;
  });

  it('is nothing without a session', async () => {
    await show(null);
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
  });

  it('is titled with the tool and repository, and attaches to the job', async () => {
    await show(inJob({ kind: 'shared_source' }));
    expect(screen.getByRole('heading', { level: 2 })).toHaveTextContent('Claude in golem-plugins');
    expect(region()).toHaveTextContent('started by “Give one shared source”');
    expect(region()).not.toHaveTextContent(ENDS_WITH_PAGE_NOTICE);
    expect(region()).not.toHaveTextContent('Sessions tab');
    expect(screen.getByTestId('xterm')).toHaveTextContent('/ws/terminal/agent?job=job-1');
    expect(buttons()).toEqual(['Hide', 'End session']);
  });

  it.each([
    { tool: 'claude', resumable: true },
    { tool: 'copilot', resumable: false },
  ] as const)('says that a session of $tool without a job ends with the page', async ({ tool, resumable }) => {
    await show(agentSessionFixture({ tool }));
    expect(region()).toHaveTextContent(ENDS_WITH_PAGE_NOTICE);
    expect(region().textContent?.includes('resume it from the Sessions tab')).toBe(resumable);
    expect(screen.getByTestId('xterm')).toHaveTextContent('/ws/terminal/agent?repoId=kite&kind=work');
    expect(terminal.props?.hosted).toBeUndefined();
  });

  it('says that it is starting, and has no terminal until there is a session', async () => {
    const { end, showNext } = await show(agentSessionFixture({ pending: 'start' }));
    expect(screen.getByRole('status')).toHaveTextContent('starting…');
    expect(region()).toHaveTextContent('Starting the agent…');
    expect(region()).not.toHaveTextContent(ENDS_WITH_PAGE_NOTICE);
    expect(screen.queryByTestId('xterm')).toBeNull();
    fireEvent.click(button('End session'));
    expect(end).toHaveBeenCalledOnce();
    await showNext(inJob());
    expect(screen.getByTestId('xterm')).toBeInTheDocument();
    expect(screen.getByRole('status')).toBeEmptyDOMElement();
  });

  it('hides, ends and reports the end of its session', async () => {
    const agent = await show(inJob());
    fireEvent.click(button('Hide'));
    expect(agent.toggleHidden).toHaveBeenCalledOnce();
    fireEvent.click(button('End session'));
    expect(agent.end).toHaveBeenCalledOnce();
    act(() => terminal.props?.onEnd());
    expect(agent.finished).toHaveBeenCalledExactlyOnceWith(1);
  });

  it('keeps the same terminal, out of sight, while it is hidden', async () => {
    const { showNext } = await show(inJob());
    await showNext(inJob({ hidden: true }));
    expect(screen.getByTestId('xterm').closest('.invisible')).toHaveClass('h-0', 'overflow-hidden');
    await showNext(inJob());
    expect(screen.getByTestId('xterm').closest('.invisible')).toBeNull();
    expect(terminal.mounts).toBe(1);
  });

  it('can be closed or resumed once the session is over, and still shows what it said', async () => {
    const agent = await show(inJob());
    await agent.showNext(inJob({ ended: true }));
    expect(screen.getByRole('status')).toHaveTextContent('the session has ended');
    expect(terminal.mounts).toBe(1);
    expect(buttons()).toEqual(['Resume', 'Hide', 'Close']);
    fireEvent.click(button('Resume'));
    expect(agent.resume).toHaveBeenCalledOnce();
    fireEvent.click(button('Close'));
    expect(agent.end).toHaveBeenCalledOnce();
  });

  it.each([
    { what: 'of Copilot', session: inJob({ ended: true, tool: 'copilot' }) },
    { what: 'without a job', session: agentSessionFixture({ ended: true }) },
  ])('offers no Resume for an ended session $what', async ({ session }) => {
    await show(session);
    expect(buttons()).toEqual(['Hide', 'Close']);
    expect(region()).not.toHaveTextContent(ENDS_WITH_PAGE_NOTICE);
  });

  it.each([
    { session: inJob({ pending: 'end' }), says: 'ending…', waits: ['End session'] },
    { session: inJob({ pending: 'resume', ended: true }), says: 'resuming…', waits: ['Resume', 'Close'] },
  ])('says $says and waits for the server', async ({ session, says, waits }) => {
    await show(session);
    expect(screen.getByRole('status')).toHaveTextContent(says);
    for (const name of waits) expect(button(name)).toBeDisabled();
    expect(button('Hide')).toBeEnabled();
  });

  it('says while its socket is opened again', async () => {
    await show(inJob());
    act(() => terminal.props?.hosted?.onReconnecting(true));
    expect(screen.getByRole('status')).toHaveTextContent(RECONNECTING_TEXT);
    act(() => terminal.props?.hosted?.onReconnecting(false));
    expect(screen.getByRole('status')).toBeEmptyDOMElement();
  });

  it('says that another window shows the session, and takes it back with a new terminal', async () => {
    const { takeBack, showNext } = await show(inJob());
    act(() => terminal.props?.hosted?.onTakenOver('Another window shows it.'));
    expect(screen.getByRole('alert')).toHaveTextContent('Another window shows it.');
    fireEvent.click(button(TAKE_BACK_LABEL));
    expect(takeBack).toHaveBeenCalledOnce();
    await showNext(inJob({ key: 2 }));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(terminal.mounts).toBe(2);
  });

  it('offers nothing to take back once the session is over', async () => {
    const { showNext } = await show(inJob());
    act(() => terminal.props?.hosted?.onTakenOver('Another window shows it.'));
    await showNext(inJob({ ended: true }));
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('names a repository that is not listed by its id, and a session of an unknown purpose by nothing', async () => {
    await show(inJob({ repoId: 'gone', kind: 'future' as never }));
    expect(screen.getByRole('heading', { level: 2 })).toHaveTextContent('Claude in gone');
    expect(region()).not.toHaveTextContent('started by');
  });
});
