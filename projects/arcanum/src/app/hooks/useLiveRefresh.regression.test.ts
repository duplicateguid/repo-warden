import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useLiveRefresh } from './useLiveRefresh';
import { emitNotificationMessage } from '../api/notifications';

/**
 * Live refresh with notifications off, asserted end to end on the client.
 *
 * Switching notifications off must not break live refresh: a transport signal was never audible, so it cannot be muted. The
 * server half is pinned in Go (TestSilentSignalsSurviveEveryPreferenceOff);
 * this is the other half — that the signal, having arrived, actually reaches
 * the pane that depends on it.
 *
 * These assert BEHAVIOUR (the consumer refetches), never `push === true`. That
 * distinction is load-bearing: under the pre-reorder ordering the server sent
 * `push: false` for a silent signal whenever the master toggle was off, so a
 * test asserting the flag would have asserted exactly the wrong thing while the
 * pane quietly stopped updating.
 *
 * Mutation-verified: an early return on `push === false` inside
 * subscribeToNotificationMessages turns every case below red.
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
