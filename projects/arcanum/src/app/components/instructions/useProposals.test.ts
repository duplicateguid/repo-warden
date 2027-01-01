import { act, renderHook, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { api } from '../../api/client';
import { proposalFixture } from './passFixtures';
import { useProposals } from './useProposals';

describe('useProposals', () => {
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
});
