import { act, renderHook, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import type { AgentDockControl, AgentSession } from '../instructions/agentSession';
import { agentControl, agentSessionFixture } from '../instructions/passFixtures';
import { sessionJob } from './jobsFixture';
import { askDock, useDockRequests, useShowSession } from './sessionDock';

const JOB = sessionJob();

function dock(session: AgentSession | null = null) {
  const calls: string[] = [];
  const agent: AgentDockControl = {
    ...agentControl(session),
    open: vi.fn(() => void calls.push('open')),
    resume: vi.fn(() => void calls.push('resume')),
    takeBack: vi.fn(),
  };
  return { agent, calls };
}
const answerWith = (agent: AgentDockControl) => renderHook((shown: AgentDockControl) => useDockRequests(shown), { initialProps: agent });

describe('a request for the terminal', () => {
  it.each([
    { action: 'open', want: ['open'] },
    { action: 'resume', want: ['open', 'resume'] },
  ] as const)('to $action is answered once, at once', ({ action, want }) => {
    const { agent, calls } = dock();
    const { rerender } = answerWith(agent);
    act(() => askDock(action, JOB));
    rerender({ ...agent });
    expect(calls).toEqual(want);
    expect(agent.open).toHaveBeenCalledWith(JOB);
  });

  it('waits for the page that answers it', () => {
    askDock('open', JOB);
    const first = dock();
    answerWith(first.agent).unmount();
    expect(first.calls).toEqual(['open']);
    const second = dock();
    answerWith(second.agent);
    expect(second.calls).toEqual([]);
  });

  it('is replaced by the next one', () => {
    askDock('resume', JOB);
    askDock('open', sessionJob({ id: 'other' }));
    const { agent, calls } = dock();
    answerWith(agent);
    expect(calls).toEqual(['open']);
    expect(agent.open).toHaveBeenCalledWith(expect.objectContaining({ id: 'other' }));
  });

  it.each([
    { what: 'the ended session of the dismissed job', session: agentSessionFixture({ jobId: 'ses', ended: true }), ends: 1 },
    { what: 'one that runs', session: agentSessionFixture({ jobId: 'ses' }), ends: 0 },
    { what: 'that of another job', session: agentSessionFixture({ jobId: 'other', ended: true }), ends: 0 },
    { what: 'none', session: null, ends: 0 },
  ])('to forget takes the terminal away only for the job that is gone, with $what', ({ session, ends }) => {
    const { agent } = dock(session);
    answerWith(agent);
    act(() => askDock('forget', JOB));
    expect(agent.end).toHaveBeenCalledTimes(ends);
    expect(agent.open).not.toHaveBeenCalled();
  });
});

describe('useShowSession', () => {
  function Where() {
    const { pathname, search } = useLocation();
    return <span data-testid="where">{pathname + search}</span>;
  }

  it.each([
    { from: '/', want: '/familiars?tab=jobs&job=ses' },
    { from: '/repo/r1', want: '/familiars?tab=jobs&job=ses' },
    { from: '/familiars?tab=instructions', want: '/familiars?tab=instructions' },
  ])('asks from $from and ends on $want', ({ from, want }) => {
    const wrapper = ({ children }: { children: ReactNode }) => (
      <MemoryRouter initialEntries={[from]}>
        {children}
        <Where />
      </MemoryRouter>
    );
    const { result } = renderHook(() => useShowSession(), { wrapper });
    act(() => result.current('resume', JOB));
    expect(screen.getByTestId('where')).toHaveTextContent(want);
    const { agent, calls } = dock();
    answerWith(agent);
    expect(calls).toEqual(['open', 'resume']);
  });
});
