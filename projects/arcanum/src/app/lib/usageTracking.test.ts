import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const reportUsage = vi.hoisted(() => vi.fn());
vi.mock('../api/client', () => ({ reportUsage }));

import {
  formatAgo, formatDay, formatDuration, installErrorReporting, share, trackError, trackFeature, useTrackView, viewName,
} from './usageTracking';

beforeEach(() => {
  reportUsage.mockReset();
});

describe('viewName', () => {
  it.each([
    { path: '/', want: 'Repositories view' },
    { path: '/pull-requests', want: 'Pull Requests view' },
    { path: '/repo/abc/overview', want: 'Repository details' },
    { path: '/stats/', want: 'Stats view' },
    { path: '/achievements', want: 'Achievements view' },
    { path: '/nowhere', want: undefined },
  ])('names $path', ({ path, want }) => {
    expect(viewName(path)).toBe(want);
  });
});

describe('tracking', () => {
  it('reports features and errors', () => {
    trackFeature('Docs server started');
    trackError('UI', 'boom');
    trackError('UI', '');
    expect(reportUsage.mock.calls).toEqual([
      [{ kind: 'feature', name: 'Docs server started' }],
      [{ kind: 'error', source: 'UI', message: 'boom' }],
    ]);
  });

  it('never throws when reporting does', () => {
    reportUsage.mockImplementation(() => { throw new Error('offline'); });
    expect(() => trackFeature('x')).not.toThrow();
  });

  it('counts a view once per change of route', () => {
    const { rerender } = renderHook(({ path }) => useTrackView(path), { initialProps: { path: '/' } });
    rerender({ path: '/' });
    rerender({ path: '/codex' });
    rerender({ path: '/nowhere' });
    expect(reportUsage.mock.calls.map(([event]) => event.name)).toEqual(['Repositories view', 'Codex view']);
  });

  it('reports uncaught errors until uninstalled', () => {
    const uninstall = installErrorReporting();
    window.dispatchEvent(new ErrorEvent('error', { message: 'TypeError in PRRow' }));
    const rejection = new Event('unhandledrejection') as PromiseRejectionEvent;
    Object.assign(rejection, { reason: new Error('fetch failed') });
    window.dispatchEvent(rejection);
    const plain = new Event('unhandledrejection') as PromiseRejectionEvent;
    Object.assign(plain, { reason: 'plain text' });
    window.dispatchEvent(plain);
    const silent = new Event('unhandledrejection') as PromiseRejectionEvent;
    Object.assign(silent, { reason: 42 });
    window.dispatchEvent(silent);
    uninstall();
    window.dispatchEvent(new ErrorEvent('error', { message: 'after' }));
    expect(reportUsage.mock.calls.map(([event]) => event.message)).toEqual(['TypeError in PRRow', 'fetch failed', 'plain text']);
  });
});

describe('formatting', () => {
  const now = new Date('2026-12-24T12:00:00Z');

  it.each([
    { iso: '2026-12-24T11:59:40Z', want: 'just now' },
    { iso: '2026-12-24T11:48:00Z', want: '12m ago' },
    { iso: '2026-12-24T10:00:00Z', want: '2h ago' },
    { iso: '2026-12-23T10:00:00Z', want: 'yesterday' },
    { iso: '2026-12-19T12:00:00Z', want: '5d ago' },
    { iso: 'not a date', want: '' },
  ])('formats $iso as "$want"', ({ iso, want }) => {
    expect(formatAgo(iso, now)).toBe(want);
  });

  it('formats durations, shares and days', () => {
    expect(formatDuration(140)).toBe('0.1s');
    expect(formatDuration(1400)).toBe('1.4s');
    expect(formatDuration(65_000)).toBe('1m 5s');
    expect(share(1, 4)).toBe(25);
    expect(share(1, 0)).toBe(0);
    expect(formatDay('2026-12-24')).toBe('24 Dec');
    expect(formatDay('2026-12-10T08:00:00Z')).toMatch(/^(9|10) Dec$/);
    expect(formatDay('nope')).toBe('');
  });
});
