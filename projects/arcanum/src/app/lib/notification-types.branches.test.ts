// @vitest-environment node
import { describe, expect, it } from 'vitest';

import type { CategoryPreference, NotificationCategory, NotificationData } from './notification-types';
import {
  defaultNotificationPreferences,
  getCategoryFromType,
  getCategoryLabel,
  isMutedType,
  meetsSeverity,
  NOTIFICATION_SESSION_WAITING,
  SESSION_WAITING_CATEGORY,
  shouldDeliver,
  shouldDesktopNotify,
  shouldDigest,
} from './notification-types';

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

  // The one type without a category prefix. It must resolve here as it does on
  // the server, or the preference checks of the two sides would disagree.
  describe('session_waiting', () => {
    const waiting: NotificationData = {
      id: 'n1', type: NOTIFICATION_SESSION_WAITING, severity: 'warning', title: 'A session is waiting', timestamp: '2026-01-12T12:00:00Z', read: false,
    };
    const withSystem = (patch: Partial<CategoryPreference>) => {
      const prefs = defaultNotificationPreferences();
      prefs.categories.system = { ...prefs.categories.system, ...patch };
      return prefs;
    };

    it('is filed under system', () => {
      expect(NOTIFICATION_SESSION_WAITING).toBe('session_waiting');
      expect(SESSION_WAITING_CATEGORY).toBe('system');
      expect(getCategoryFromType(NOTIFICATION_SESSION_WAITING)).toBe(SESSION_WAITING_CATEGORY);
    });

    it.each([
      { what: 'the defaults', prefs: defaultNotificationPreferences(), deliver: true, desktop: false },
      { what: 'desktop on for system', prefs: withSystem({ desktop: true }), deliver: true, desktop: true },
      { what: 'system turned off', prefs: withSystem({ enabled: false, desktop: true }), deliver: false, desktop: false },
      { what: 'an error floor on system', prefs: withSystem({ minSeverity: 'error' }), deliver: false, desktop: false },
      { what: 'the type muted', prefs: { ...defaultNotificationPreferences(), mutedTypes: [NOTIFICATION_SESSION_WAITING] }, deliver: false, desktop: false },
    ])('follows the system preferences with $what', ({ prefs, deliver, desktop }) => {
      expect(shouldDeliver(prefs, waiting)).toBe(deliver);
      expect(shouldDesktopNotify(prefs, waiting)).toBe(desktop);
    });

    it('is never held for a digest, though another system notification is', () => {
      const prefs = defaultNotificationPreferences();
      expect(prefs.digest.enabled).toBe(true);
      expect(shouldDigest(prefs, waiting)).toBe(false);
      expect(shouldDigest(prefs, { ...waiting, type: 'system.notice' })).toBe(true);
    });

    it.each(['session_waiting.more', 'session', 'waiting'])('does not file the look-alike %s anywhere', (type) => {
      expect(getCategoryFromType(type)).toBeNull();
    });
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
