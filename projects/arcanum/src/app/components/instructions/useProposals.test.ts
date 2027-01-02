import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '../../api/client';
import { proposalFixture } from './passFixtures';
import { AGENT_POLL_MS, useProposals } from './useProposals';

const EMPTY = { proposals: [], undoLost: [], dropped: [], agentRepoIds: [] };

describe('useProposals', () => {
  afterEach(() => vi.useRealTimers());

  it('reads the list, again on focus, and keeps it when a read fails', async () => {
    const list = vi.spyOn(api, 'listInstructionProposals').mockResolvedValue({ proposals: [proposalFixture()], undoLost: [], dropped: [], agentRepoIds: [] });
    const { result } = renderHook(() => useProposals());
    await waitFor(() => expect(result.current.proposals).toHaveLength(1));
    list.mockRejectedValue(new Error('down'));
    await act(async () => void window.dispatchEvent(new Event('focus')));
    expect(result.current.error).toBe('down');
    expect(result.current.proposals).toHaveLength(1);
    list.mockResolvedValue({ proposals: [], undoLost: [], dropped: [], agentRepoIds: [] });
    await act(async () => result.current.reload());
    expect(result.current.proposals).toHaveLength(0);
    expect(result.current.error).toBe('');
  });

  it.each([
    { what: 'here', watched: true, agentRepoIds: [], reads: 2 },
    { what: 'as the list says', watched: false, agentRepoIds: ['kite'], reads: 2 },
    { what: 'nowhere', watched: false, agentRepoIds: [], reads: 1 },
  ])('while an agent works $what has read the list $reads times after a while', async ({ watched, agentRepoIds, reads }) => {
    vi.useFakeTimers();
    const list = vi.spyOn(api, 'listInstructionProposals').mockReset().mockResolvedValue({ ...EMPTY, agentRepoIds });
    renderHook(() => useProposals(watched));
    await act(() => vi.advanceTimersByTimeAsync(0));
    await act(() => vi.advanceTimersByTimeAsync(AGENT_POLL_MS));
    expect(list).toHaveBeenCalledTimes(reads);
  });

  it('forgets the notice of a deleted draft, and says why it could not', async () => {
    const dropped = [{ id: 'd1', repoId: '', droppedAt: '', files: [] }];
    const list = vi.spyOn(api, 'listInstructionProposals').mockResolvedValue({ ...EMPTY, dropped });
    const dismiss = vi.spyOn(api, 'dismissInstructionProposalNotice').mockRejectedValueOnce(new Error('down')).mockResolvedValue(undefined);
    const { result } = renderHook(() => useProposals());
    await waitFor(() => expect(result.current.dropped).toHaveLength(1));
    await act(async () => result.current.dismissDropped('d1'));
    expect(result.current.error).toBe('down');
    list.mockResolvedValue(EMPTY);
    await act(async () => result.current.dismissDropped('d1'));
    expect(dismiss).toHaveBeenLastCalledWith('d1');
    expect(result.current.dropped).toEqual([]);
  });
});
