// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  formatRelativeTime, NOTIFICATION_AGE, PR_AGE, PR_AGE_SHORT, REFRESH_AGE, USAGE_AGE,
} from './relativeTime';

const NOW = new Date('2026-06-30T21:00:00.000Z');
const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

const before = (ms: number) => new Date(NOW.getTime() - ms).toISOString();
const dateText = (ms: number) =>
  new Date(NOW.getTime() - ms).toLocaleDateString('en-US', { month: 'short', day: 'numeric' });

const STYLES = {
  plain: undefined,
  refresh: REFRESH_AGE,
  pr: PR_AGE,
  prShort: PR_AGE_SHORT,
  usage: USAGE_AGE,
  notification: NOTIFICATION_AGE,
};

type Expected = Record<keyof typeof STYLES, string>;

const JUST_NOW = 'just now';

/** One expected string for every style. */
function same(text: string, overrides: Partial<Expected> = {}): Expected {
  return {
    plain: text, refresh: text, pr: text, prShort: text.replace(' ago', ''), usage: text, notification: text, ...overrides,
  };
}

const CASES: { name: string; timestamp: string; want: Expected }[] = [
  { name: 'five minutes ahead', timestamp: before(-5 * MINUTE), want: same(JUST_NOW, { pr: '-5m ago', prShort: '-5m' }) },
  { name: 'a millisecond ahead', timestamp: before(-1), want: same(JUST_NOW, { pr: '-1m ago', prShort: '-1m' }) },
  { name: 'three days ahead', timestamp: before(-3 * DAY), want: same(JUST_NOW, { pr: '-4320m ago', prShort: '-4320m' }) },
  { name: 'this instant', timestamp: before(0), want: same(JUST_NOW, { pr: '0m ago', prShort: '0m' }) },
  { name: '59.499s', timestamp: before(59_499), want: same(JUST_NOW, { pr: '0m ago', prShort: '0m' }) },
  { name: '59.5s', timestamp: before(59_500), want: same(JUST_NOW, { pr: '0m ago', prShort: '0m', usage: '1m ago' }) },
  { name: 'one minute', timestamp: before(MINUTE), want: same('1m ago') },
  { name: 'under an hour by a second', timestamp: before(HOUR - SECOND), want: same('59m ago') },
  { name: 'under an hour by a millisecond', timestamp: before(HOUR - 1), want: same('59m ago', { usage: '1h ago' }) },
  { name: 'one hour', timestamp: before(HOUR), want: same('1h ago') },
  { name: 'under a day by a second', timestamp: before(DAY - SECOND), want: same('23h ago') },
  { name: 'under a day by a millisecond', timestamp: before(DAY - 1), want: same('23h ago', { usage: 'yesterday' }) },
  { name: 'one day', timestamp: before(DAY), want: same('1d ago', { usage: 'yesterday', notification: 'Yesterday' }) },
  { name: 'under two days', timestamp: before(2 * DAY - SECOND), want: same('1d ago', { usage: 'yesterday', notification: 'Yesterday' }) },
  { name: 'two days', timestamp: before(2 * DAY), want: same('2d ago') },
  { name: 'under a week', timestamp: before(7 * DAY - SECOND), want: same('6d ago') },
  { name: 'one week', timestamp: before(7 * DAY), want: same('7d ago', { refresh: '1w ago', notification: dateText(7 * DAY) }) },
  { name: '29 days', timestamp: before(29 * DAY), want: same('29d ago', { refresh: '4w ago', notification: dateText(29 * DAY) }) },
  {
    name: '30 days',
    timestamp: before(30 * DAY),
    want: same('30d ago', { refresh: '4w ago', pr: '1mo ago', prShort: '1mo', notification: dateText(30 * DAY) }),
  },
  {
    name: '400 days',
    timestamp: before(400 * DAY),
    want: same('400d ago', { refresh: '57w ago', pr: '13mo ago', prShort: '13mo', notification: dateText(400 * DAY) }),
  },
  ...['not a date', ''].map((timestamp) => ({
    name: `unreadable "${timestamp}"`,
    timestamp,
    want: { plain: 'NaNd ago', refresh: 'NaNw ago', pr: 'NaNmo ago', prShort: 'NaNmo', usage: '', notification: 'Invalid Date' },
  })),
];

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime(NOW);
});

afterEach(() => {
  vi.useRealTimers();
});

describe('formatRelativeTime', () => {
  it.each(CASES)('formats $name in every style', ({ timestamp, want }) => {
    const got = Object.fromEntries(
      Object.entries(STYLES).map(([style, options]) => [style, formatRelativeTime(timestamp, options)]),
    );
    expect(got).toEqual(want);
  });
});
