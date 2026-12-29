// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { barHeight, describeWindow, formatSeconds, timesLabel } from './golemStats';

describe('formatSeconds', () => {
  it.each([
    { seconds: 0, want: '0s' },
    { seconds: 1.25, want: '1.3s' },
    { seconds: 21.6, want: '21.6s' },
    { seconds: 60, want: '1m 0s' },
    { seconds: 370, want: '6m 10s' },
    { seconds: 3600, want: '1h 0m' },
    { seconds: 5400, want: '1h 30m' },
  ])('prints $seconds as $want', ({ seconds, want }) => {
    expect(formatSeconds(seconds)).toBe(want);
  });
});

describe('barHeight', () => {
  it.each([
    { seconds: 28, longest: 28, want: 100 },
    { seconds: 14, longest: 28, want: 50 },
    { seconds: 0.1, longest: 28, want: 8 },
    { seconds: 5, longest: 0, want: 8 },
  ])('scales $seconds of $longest to $want', ({ seconds, longest, want }) => {
    expect(barHeight(seconds, longest)).toBe(want);
  });
});

describe('labels', () => {
  it('describes the window', () => {
    expect(describeWindow(7)).toBe('last 7 days');
    expect(describeWindow(0)).toBe('all time');
  });

  it('counts times', () => {
    expect(timesLabel(1)).toBe('1 time');
    expect(timesLabel(4)).toBe('4 times');
  });
});
