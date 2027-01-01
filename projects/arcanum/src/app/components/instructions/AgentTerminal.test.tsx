import { act, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { AgentTerminal } from './AgentTerminal';
import { agentControl, agentSessionFixture } from './passFixtures';

const terminal = vi.hoisted(() => ({ onEnd: undefined as (() => void) | undefined }));
vi.mock('../XTerminal', () => ({
  default: ({ socketPath, onEnd }: { socketPath: string; onEnd: () => void }) => {
    terminal.onEnd = onEnd;
    return <div data-testid="xterm">{socketPath}</div>;
  },
}));

const REPOS = [{ id: 'kite', name: 'golem-plugins' }];

const show = async (control = agentControl(agentSessionFixture())) => {
  const agent = { ...control, open: vi.fn(), takeBack: vi.fn(), resume: vi.fn() };
  await act(async () => {
    render(<AgentTerminal agent={agent} repos={REPOS} />);
  });
  return agent;
};

describe('AgentTerminal', () => {
  it('is nothing without a session', async () => {
    await show(agentControl());
    expect(screen.queryByRole('region')).not.toBeInTheDocument();
  });

  // deferred: jobs-ux
  it.skip('is titled with the tool and repository, and says how it ends', async () => {
    await show(agentControl(agentSessionFixture({ kind: 'shared_source' })));
    const region = screen.getByRole('region', { name: 'Agent terminal' });
    expect(region).toHaveTextContent('Claude in golem-plugins');
    expect(region).toHaveTextContent('“Give one shared source”');
    expect(region).toHaveTextContent('ends when you close it, leave this page or reload it');
    expect(region).toHaveTextContent('resume it from the Sessions tab');
    expect(screen.getByTestId('xterm')).toHaveTextContent('/ws/terminal/agent?repoId=kite&kind=shared_source');
  });

  it('does not send a Copilot session to the Sessions tab', async () => {
    await show(agentControl(agentSessionFixture({ tool: 'copilot' })));
    expect(screen.getByRole('region')).not.toHaveTextContent('Sessions tab');
  });

  it('hides, ends and reports the end of its session', async () => {
    const agent = await show();
    fireEvent.click(screen.getByRole('button', { name: 'Hide' }));
    expect(agent.toggleHidden).toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'End session' }));
    expect(agent.end).toHaveBeenCalled();
    act(() => terminal.onEnd?.());
    expect(agent.finished).toHaveBeenCalledWith(1);
  });

  it('keeps a hidden terminal mounted', async () => {
    await show(agentControl(agentSessionFixture({ hidden: true })));
    expect(screen.getByRole('button', { name: 'Show' })).toBeInTheDocument();
    expect(screen.getByTestId('xterm')).toBeInTheDocument();
  });

  // deferred: jobs-ux
  it.skip('keeps the terminal mounted behind another tab', async () => {
    await show(agentControl(agentSessionFixture()));
    expect(screen.getByTestId('xterm')).toBeInTheDocument();
    expect(screen.getByRole('region', { hidden: true })).toHaveClass('invisible');
  });

  // deferred: jobs-ux
  it.skip('can be closed once the session is over', async () => {
    const agent = await show(agentControl(agentSessionFixture({ ended: true })));
    expect(screen.getByRole('region')).toHaveTextContent('the session has ended');
    fireEvent.click(screen.getByRole('button', { name: 'Close terminal' }));
    expect(agent.end).toHaveBeenCalled();
  });
});
