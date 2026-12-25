import { afterEach, describe, expect, it, vi } from 'vitest';

import type { NotificationCategory } from './notification-types';
import {
  formatRelativeTime,
  getCategoryFromType,
  getCategoryLabel,
  isMutedType,
  meetsSeverity,
} from './notification-types';

afterEach(() => {
  vi.useRealTimers();
});

describe('notification type category branches', () => {
  it.each([
    ['refresh.completed', 'refresh'],
    ['security.scan.failed', 'security'],
    ['command.finished', 'command'],
    ['system.notice', 'system'],
  ] as const)('returns the known category prefix for %s', (type, expected) => {
    expect(getCategoryFromType(type)).toBe(expected);
  });

  // Unknown prefixes must not be folded into a real category. Go's ShouldDeliver
  // drops them, so filing a stale cluster.* or plugin.* row under System would
  // show the user something the server has already decided does not exist.
  it.each([
    ['unknown.event'],
    [''],
    ['cluster.health.warning'],
    ['plugin.updated'],
  ] as const)('returns null for the unknown category %s', (type) => {
    expect(getCategoryFromType(type)).toBeNull();
  });

  it('returns configured labels and falls back for unexpected category values', () => {
    expect(getCategoryLabel('security')).toBe('Security');
    expect(getCategoryLabel('legacy' as NotificationCategory)).toBe('legacy');
  });
});

describe('notification preferences helpers', () => {
  it.each([
    ['error', 'warning', true],
    ['info', 'warning', false],
    ['unknown', 'warning', false],
    ['warning', 'unknown', true],
  ])('checks whether %s meets %s severity', (severity, minSeverity, expected) => {
    expect(meetsSeverity(severity, minSeverity)).toBe(expected);
  });

  it('checks muted notification types', () => {
    expect(isMutedType('refresh.completed', ['refresh.completed'])).toBe(true);
    expect(isMutedType('security.scan', ['refresh.completed'])).toBe(false);
  });
});

describe('formatRelativeTime', () => {
  it.each([
    ['future timestamps', '2026-06-30T21:00:01.000Z', 'just now'],
    ['recent timestamps', '2026-06-30T20:59:30.000Z', 'just now'],
    ['minutes', '2026-06-30T20:55:00.000Z', '5m ago'],
    ['hours', '2026-06-30T18:00:00.000Z', '3h ago'],
    ['yesterday', '2026-06-29T20:00:00.000Z', 'Yesterday'],
    ['days', '2026-06-27T21:00:00.000Z', '3d ago'],
  ])('formats %s relatively', (_name, timestamp, expected) => {
    vi.setSystemTime(new Date('2026-06-30T21:00:00.000Z'));

    expect(formatRelativeTime(timestamp)).toBe(expected);
  });

  it('formats older timestamps with month and day', () => {
    const timestamp = '2026-06-01T21:00:00.000Z';
    vi.setSystemTime(new Date('2026-06-30T21:00:00.000Z'));

    expect(formatRelativeTime(timestamp)).toBe(new Date(timestamp).toLocaleDateString('en-US', { month: 'short', day: 'numeric' }));
  });
});
