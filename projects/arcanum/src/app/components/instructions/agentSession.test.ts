import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { agentSocketPath, isOpen, NO_AGENT, useAgentSession } from './agentSession';

const NO_JOBS = { jobs: [], runtime: null, loaded: true, error: '' };

const show = () => {
  const onOver = vi.fn();
  const { result } = renderHook(() => useAgentSession(onOver, NO_JOBS));
  return { result, onOver };
};

describe('useAgentSession', () => {
  it('opens one terminal at a time', () => {
    const { result } = show();
    act(() => result.current.start('kite', 'work', 'claude'));
    act(() => result.current.start('busy', 'draft', 'claude'));
    expect(result.current.session).toMatchObject({ key: 1, repoId: 'kite', kind: 'work', hidden: false, ended: false });
  });

  // deferred: jobs-ux
  it.skip('ends an open session once, and does nothing without one', () => {
    const { result, onOver } = show();
    act(() => result.current.end());
    expect(onOver).not.toHaveBeenCalled();
    act(() => result.current.start('kite', 'work', 'claude'));
    act(() => result.current.end());
    expect(result.current.session).toBeNull();
    expect(onOver).toHaveBeenCalledTimes(1);
  });

  it('keeps a finished terminal, and counts it over only once', () => {
    const { result, onOver } = show();
    act(() => result.current.start('kite', 'work', 'claude'));
    act(() => result.current.finished(99));
    expect(onOver).not.toHaveBeenCalled();
    act(() => result.current.finished(1));
    act(() => result.current.finished(1));
    expect(result.current.session?.ended).toBe(true);
    act(() => result.current.end());
    expect(onOver).toHaveBeenCalledTimes(1);
  });

  it('starts another in place of a finished one', () => {
    const { result } = show();
    act(() => result.current.start('kite', 'work', 'claude'));
    act(() => result.current.finished(1));
    act(() => result.current.start('busy', 'draft', 'copilot'));
    expect(result.current.session).toMatchObject({ key: 2, repoId: 'busy', tool: 'copilot', ended: false });
  });

  it('folds and unfolds the terminal, if there is one', () => {
    const { result } = show();
    act(() => result.current.toggleHidden());
    expect(result.current.session).toBeNull();
    act(() => result.current.start('kite', 'work', 'claude'));
    act(() => result.current.toggleHidden());
    expect(result.current.session?.hidden).toBe(true);
    act(() => result.current.toggleHidden());
    expect(result.current.session?.hidden).toBe(false);
  });
});

describe('agent session helpers', () => {
  it('asks by repository and kind only', () => {
    expect(agentSocketPath({ repoId: 'a&b', kind: 'shared_source' })).toBe('/ws/terminal/agent?repoId=a%26b&kind=shared_source');
  });

  it('has no terminal to offer by default', () => {
    NO_AGENT.start('kite', 'work', 'claude');
    NO_AGENT.end();
    NO_AGENT.finished(1);
    NO_AGENT.toggleHidden();
    expect(isOpen(NO_AGENT.session)).toBe(false);
  });
});
