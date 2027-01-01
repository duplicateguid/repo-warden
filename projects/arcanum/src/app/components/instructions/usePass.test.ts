import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '../../api/client';
import { passFixture } from './passFixtures';
import { PASS_POLL_MS, usePass } from './usePass';

describe('usePass', () => {
  const get = vi.spyOn(api, 'getInstructionPass');
  const post = vi.spyOn(api, 'startInstructionPass');
  const stop = vi.spyOn(api, 'cancelInstructionPass');
  beforeEach(() => {
    get.mockReset().mockResolvedValue({});
    post.mockReset();
    stop.mockReset();
  });
  afterEach(() => vi.useRealTimers());

  const hook = () => {
    const ended = vi.fn();
    return { ended, ...renderHook(() => usePass(ended)) };
  };

  it('follows a running pass until it ends, and says so once', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    post.mockResolvedValue({ pass: passFixture() });
    const { result, ended } = hook();
    await act(() => result.current.start('main'));
    expect(post).toHaveBeenCalledWith('main');
    expect(result.current.running).toBe(true);
    get.mockResolvedValue({ pass: passFixture({ status: 'succeeded', proposalId: 'p' }) });
    await act(() => vi.advanceTimersByTimeAsync(PASS_POLL_MS));
    expect(ended).toHaveBeenCalledOnce();
    expect(result.current.pass).toBeNull();
    await act(async () => void window.dispatchEvent(new Event('focus')));
    expect(ended).toHaveBeenCalledOnce();
  });

  it('keeps a failed pass until it is dismissed, and drops nothing on a later start', async () => {
    get.mockResolvedValue({ pass: passFixture({ status: 'failed', error: 'no' }) });
    const { result, ended } = hook();
    await waitFor(() => expect(result.current.pass?.error).toBe('no'));
    act(() => result.current.dismiss());
    expect(result.current.pass).toBeNull();
    post.mockResolvedValue({ pass: passFixture({ id: 'pass-2' }) });
    await act(() => result.current.start('main'));
    expect(result.current.pass?.id).toBe('pass-2');
    expect(ended).not.toHaveBeenCalled();
  });

  it('rejects a refused start with the reason', async () => {
    post.mockRejectedValue(new Error('not offered'));
    const { result } = hook();
    await expect(act(() => result.current.start('main'))).rejects.toThrow('not offered');
  });

  it('cancels, and reads again when that fails', async () => {
    get.mockResolvedValue({ pass: passFixture() });
    const { result, ended } = hook();
    await waitFor(() => expect(result.current.running).toBe(true));
    stop.mockRejectedValueOnce(new Error('no pass is running'));
    await act(async () => result.current.cancel());
    expect(get).toHaveBeenCalledTimes(2);
    stop.mockResolvedValue({ pass: passFixture({ status: 'stopped' }) });
    await act(async () => result.current.cancel());
    expect(result.current.pass?.status).toBe('stopped');
    expect(ended).toHaveBeenCalledOnce();
  });

  it('says why the pass cannot be read', async () => {
    get.mockRejectedValue(new Error('down'));
    const { result } = hook();
    await waitFor(() => expect(result.current.error).toBe('down'));
  });
});
