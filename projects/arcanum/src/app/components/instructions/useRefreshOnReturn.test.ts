import { act, renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { useRefreshOnReturn } from './useRefreshOnReturn';

describe('useRefreshOnReturn', () => {
  it('refreshes on the one focus after it was asked to', () => {
    const refresh = vi.fn();
    const { result } = renderHook(() => useRefreshOnReturn(refresh));
    const focus = () => act(() => void window.dispatchEvent(new Event('focus')));
    focus();
    expect(refresh).not.toHaveBeenCalled();
    result.current();
    focus();
    focus();
    expect(refresh).toHaveBeenCalledOnce();
  });
});
