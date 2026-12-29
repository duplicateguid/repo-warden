// @vitest-environment node
import { describe, expect, it, vi } from 'vitest';

import { WORKTREE_STATES } from '../../api/client';
import { formatInState, NO_VALUE, STATE_META } from './stateMeta';

const NOW = Date.parse('2026-01-12T12:00:00Z');
const ago = (ms: number) => new Date(NOW - ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe('STATE_META', () => {
  it('ranks every state in urgency order with its own label and a theme variable', () => {
    expect(WORKTREE_STATES.map((state) => STATE_META[state].order)).toEqual(WORKTREE_STATES.map((_, i) => i));
    expect(new Set(WORKTREE_STATES.map((state) => STATE_META[state].label)).size).toBe(WORKTREE_STATES.length);
    for (const state of WORKTREE_STATES) expect(STATE_META[state].colorVar).toMatch(/^--arc-/);
  });
});

describe('formatInState', () => {
  it.each([
    ['nothing', undefined, NO_VALUE],
    ['an empty string', '', NO_VALUE],
    ['an unreadable time', 'soon', NO_VALUE],
    ['a future time', ago(-HOUR), '<1 min'],
    ['under a minute', ago(MIN - 1), '<1 min'],
    ['one minute', ago(MIN), '1 min'],
    ['the last minute', ago(HOUR - 1), '59 min'],
    ['one hour', ago(HOUR), '1 h'],
    ['the last hour', ago(DAY - 1), '23 h'],
    ['one day', ago(DAY), '1 d'],
    ['many days', ago(45 * DAY), '45 d'],
  ])('words %s', (_what, since, expected) => {
    expect(formatInState(since, NOW)).toBe(expected);
  });

  it('reads the clock when no time is given', () => {
    vi.spyOn(Date, 'now').mockReturnValue(NOW);
    expect(formatInState(ago(5 * MIN))).toBe('5 min');
    vi.restoreAllMocks();
  });
});
