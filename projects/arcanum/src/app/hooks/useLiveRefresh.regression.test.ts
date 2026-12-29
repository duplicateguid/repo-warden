import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useLiveRefresh } from './useLiveRefresh';
import { emitNotificationMessage } from '../api/notifications';

/**
 * Live refresh with notifications off, end to end on the client. A silent signal is
 * transport, so it must still reach the pane that depends on it (ADR 011). The
 * server half is TestSilentSignalsSurviveEveryPreferenceOff in Go.
 *
 * Assert that the consumer refetches, never that `push === true`: the flag can be
 * right while the pane has stopped updating. An early return on `push === false`
 * in subscribeToNotificationMessages fails every case below.
 */

const SILENT_TYPES = [
  'system.update',
  'security.scan.complete',
  'refresh.pr.complete',
];

function emitSilent(type: string, decisions: { push?: boolean; inbox?: boolean }): void {
  emitNotificationMessage({
    type: 'notification',
    data: {
      id: `sig-${type}`,
      type,
      severity: 'info',
      title: 'signal',
      timestamp: '2026-08-27T00:00:00.000Z',
      read: false,
      silent: true,
    },
    ...decisions,
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('live refresh survives every notification preference being off', () => {
  it.each(SILENT_TYPES.map(t => [t]))(
    'refetches on %s even when the server marks it unpushable',
    (type) => {
      const onRefresh = vi.fn();
      renderHook(() => useLiveRefresh([type], onRefresh, { debounceMs: 1 }));

      // push:false is what the server sent for a silent signal with the master
      // toggle off, before the reorder. inbox:false because transport is never
      // history. The pane must refresh anyway: that is the whole point.
      act(() => {
        emitSilent(type, { push: false, inbox: false });
        vi.advanceTimersByTime(50);
      });

      expect(onRefresh).toHaveBeenCalledTimes(1);
    },
  );

  it('refetches when the server sends no decisions at all', () => {
    const onRefresh = vi.fn();
    renderHook(() => useLiveRefresh(['refresh.pr.complete'], onRefresh, { debounceMs: 1 }));

    act(() => {
      emitSilent('refresh.pr.complete', {});
      vi.advanceTimersByTime(50);
    });

    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

  it('refetches when the server marks it pushable, as it does after the reorder', () => {
    const onRefresh = vi.fn();
    renderHook(() => useLiveRefresh(['refresh.pr.complete'], onRefresh, { debounceMs: 1 }));

    act(() => {
      emitSilent('refresh.pr.complete', { push: true, inbox: false });
      vi.advanceTimersByTime(50);
    });

    expect(onRefresh).toHaveBeenCalledTimes(1);
  });
});
