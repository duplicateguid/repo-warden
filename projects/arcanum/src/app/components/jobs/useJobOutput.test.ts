import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { JobOutputHandlers } from '../../api/client';
import { MAX_OUTPUT_LINES, useJobOutput } from './useJobOutput';

const mocks = vi.hoisted(() => ({ stream: vi.fn(), refresh: vi.fn(), close: vi.fn() }));
vi.mock('../../api/client', () => ({ streamJobOutput: mocks.stream }));
vi.mock('./jobStore', () => ({ refreshJobs: mocks.refresh }));

const handlers = () => mocks.stream.mock.lastCall![2] as JobOutputHandlers;
const from = () => mocks.stream.mock.lastCall![1] as number;
const lines = (count: number) => Array.from({ length: count }, (_, i) => ({ line: `l${i}`, offset: i + 1 }));

describe('useJobOutput', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.clearAllMocks();
    mocks.stream.mockReturnValue(mocks.close);
  });
  afterEach(() => vi.useRealTimers());

  it('follows from the start, and notes the end', () => {
    const { result, unmount } = renderHook(() => useJobOutput('j1'));
    expect(mocks.stream).toHaveBeenCalledWith('j1', 0, expect.anything());
    act(() => handlers().onLines(lines(2)));
    act(() => handlers().onDone({} as never));
    expect(result.current).toMatchObject({ lines: lines(2), ended: true, truncated: false, error: '' });
    expect(mocks.refresh).toHaveBeenCalledOnce();
    unmount();
    expect(mocks.close).toHaveBeenCalled();
  });

  it('reconnects from the last offset when cut off, waiting longer each time it gets nothing', () => {
    renderHook(() => useJobOutput('j1'));
    act(() => handlers().onLines(lines(3)));
    act(() => handlers().onCut());
    act(() => vi.advanceTimersByTime(1000));
    expect(mocks.stream).toHaveBeenCalledTimes(2);
    expect(from()).toBe(3);
    act(() => handlers().onCut());
    act(() => vi.advanceTimersByTime(1000));
    expect(mocks.stream).toHaveBeenCalledTimes(2);
    act(() => vi.advanceTimersByTime(1000));
    expect(mocks.stream).toHaveBeenCalledTimes(3);
    act(() => handlers().onHeartbeat!());
    act(() => handlers().onCut());
    act(() => vi.advanceTimersByTime(1000));
    expect(mocks.stream).toHaveBeenCalledTimes(4);
  });

  it('does not reconnect once unmounted', () => {
    const { unmount } = renderHook(() => useJobOutput('j1'));
    act(() => handlers().onCut());
    unmount();
    act(() => vi.advanceTimersByTime(60_000));
    expect(mocks.stream).toHaveBeenCalledOnce();
  });

  it('keeps the newest lines only', () => {
    const { result } = renderHook(() => useJobOutput('j1'));
    act(() => handlers().onLines(lines(MAX_OUTPUT_LINES + 2)));
    expect(result.current.truncated).toBe(true);
    expect(result.current.lines).toHaveLength(MAX_OUTPUT_LINES);
    expect(result.current.lines[0].line).toBe('l2');
  });

  it('keeps an error until asked to try again', () => {
    const { result } = renderHook(() => useJobOutput('j1'));
    act(() => handlers().onError('gone'));
    expect(result.current.error).toBe('gone');
    act(() => result.current.retry());
    expect(result.current.error).toBe('');
    expect(mocks.stream).toHaveBeenCalledTimes(2);
    expect(from()).toBe(0);
  });
});
