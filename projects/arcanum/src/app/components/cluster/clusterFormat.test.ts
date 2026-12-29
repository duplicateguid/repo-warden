// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest';
import { chartCount, eventKey, formatEventAge, groupChartsByRepo, isCriticalReason } from './clusterFormat';

const NOW = new Date('2026-12-25T12:00:00Z');
const ago = (ms: number) => new Date(NOW.getTime() - ms).toISOString();
const chart = (chartName: string, repoName: string) => ({ chartName, repoName, chartVersion: '1', repoPath: chartName });

describe('cluster format helpers', () => {
  afterEach(() => vi.useRealTimers());

  it.each([
    ['', '—'],
    [ago(1_000), '<1m'],
    [ago(5 * 60_000), '5m'],
    [ago(3 * 3_600_000), '3h'],
    [ago(50 * 3_600_000), '2d'],
  ])('ages %j as %s', (timestamp, want) => {
    vi.useFakeTimers({ now: NOW });
    expect(formatEventAge(timestamp)).toBe(want);
  });

  it.each([
    ['CrashLoopBackOff', true],
    ['Error', true],
    ['OOMKilled', true],
    ['ImagePullBackOff', false],
  ])('rates %s as critical: %s', (reason, want) => {
    expect(isCriticalReason(reason)).toBe(want);
  });

  it.each([
    [1, '1 chart'],
    [2, '2 charts'],
  ])('counts %i', (count, want) => {
    expect(chartCount(count)).toBe(want);
  });

  it('groups charts by repository in first-seen order', () => {
    const groups = groupChartsByRepo([chart('a', 'one'), chart('b', 'two'), chart('c', 'one')]);
    expect([...groups].map(([repo, list]) => [repo, list.map((c) => c.chartName)])).toEqual([
      ['one', ['a', 'c']],
      ['two', ['b']],
    ]);
  });

  it('keys an event by everything that identifies it', () => {
    const event = { namespace: 'n', type: 't', reason: 'r', object: 'o', firstSeen: 'f', lastSeen: 'l', message: 'm', count: 1 };
    expect(eventKey(event)).toBe('n-t-r-o-f-l');
  });
});
