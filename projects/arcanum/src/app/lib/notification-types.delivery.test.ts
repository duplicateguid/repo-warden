// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  defaultNotificationPreferences,
  isDigestType,
  shouldDeliver,
  shouldDesktopNotify,
  shouldDigest,
  type NotificationCategory,
  type NotificationData,
  type NotificationPreferences,
  type Severity,
} from './notification-types';

function notif(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'refresh.complete',
    severity: 'info',
    title: 'Refresh finished',
    timestamp: '2026-06-27T00:00:00.000Z',
    read: false,
    ...overrides,
  };
}

function withCategory(
  base: NotificationPreferences,
  cat: NotificationCategory,
  patch: Partial<NotificationPreferences['categories'][NotificationCategory]>,
): NotificationPreferences {
  return {
    ...base,
    categories: { ...base.categories, [cat]: { ...base.categories[cat], ...patch } },
  };
}

describe('shouldDeliver — category × severity matrix', () => {
  const floors: Severity[] = ['info', 'warning', 'error'];
  const ladder: Severity[] = ['info', 'warning', 'error'];
  const order: Record<string, number> = { info: 0, warning: 1, error: 2 };

  // Every floor/severity combination on the ladder. Success is deliberately
  // absent here: it is not a magnitude, so it has its own axis and its own
  // grid below.
  const cases = floors.flatMap((floor) =>
    ladder.map((sev) => [floor, sev, order[sev] >= order[floor]] as const),
  );

  it.each(cases)('floor %s vs severity %s → delivered=%s', (floor, sev, expected) => {
    const prefs = withCategory(defaultNotificationPreferences(), 'refresh', { minSeverity: floor });
    expect(shouldDeliver(prefs, notif({ type: 'refresh.complete', severity: sev }))).toBe(expected);
  });

  // Success must depend ONLY on includeSuccess, never on the floor. If these
  // ever start tracking the floor, success has slid back onto the ladder.
  const successCases = floors.flatMap((floor) =>
    [true, false].map((includeSuccess) => [floor, includeSuccess] as const),
  );

  it.each(successCases)(
    'floor %s with includeSuccess=%s governs success independently',
    (floor, includeSuccess) => {
      const prefs = withCategory(defaultNotificationPreferences(), 'refresh', {
        minSeverity: floor,
        includeSuccess,
      });
      expect(shouldDeliver(prefs, notif({ type: 'refresh.complete', severity: 'success' }))).toBe(
        includeSuccess,
      );
    },
  );
});

describe('shouldDeliver — gates', () => {
  it('drops everything when the master switch is off', () => {
    const prefs = { ...defaultNotificationPreferences(), enabled: false };
    expect(shouldDeliver(prefs, notif())).toBe(false);
  });

  it('drops fully-qualified muted types but not bare category names', () => {
    const prefs = { ...defaultNotificationPreferences(), mutedTypes: ['refresh.complete'] };
    expect(shouldDeliver(prefs, notif({ type: 'refresh.complete' }))).toBe(false);
    // A bare category name must never appear in mutedTypes and must not match.
    expect(shouldDeliver({ ...prefs, mutedTypes: ['refresh'] }, notif({ type: 'refresh.complete' }))).toBe(true);
  });

  it('REGRESSION (B1): disabling a category suppresses its notifications', () => {
    const base = defaultNotificationPreferences();
    const enabled = notif({ type: 'security.scan.complete', severity: 'warning' });
    expect(shouldDeliver(base, enabled)).toBe(true);

    const off = withCategory(base, 'security', { enabled: false });
    expect(shouldDeliver(off, enabled)).toBe(false);
    // Other categories keep delivering — the mute is scoped, not global.
    expect(shouldDeliver(off, notif({ type: 'refresh.complete' }))).toBe(true);
  });

  it('lets digest summaries through without the severity checks', () => {
    const base = defaultNotificationPreferences();
    const summary = notif({ type: 'refresh.digest', severity: 'info', transient: true });
    expect(isDigestType(summary.type)).toBe(true);
    expect(shouldDeliver(base, summary)).toBe(true);
  });
});

describe('shouldDesktopNotify', () => {
  it('is true only when the category opts into desktop and delivery passes', () => {
    const base = defaultNotificationPreferences();
    expect(shouldDesktopNotify(base, notif())).toBe(false);
    const desktop = withCategory(base, 'refresh', { desktop: true });
    expect(shouldDesktopNotify(desktop, notif())).toBe(true);
    const off = withCategory(desktop, 'refresh', { enabled: false });
    expect(shouldDesktopNotify(off, notif())).toBe(false);
  });
});

describe('shouldDigest — mirrors the server rule', () => {
  it.each([
    ['digest off → never digested', { enabled: false }, notif(), false],
    ['silent → never digested', { enabled: true }, notif({ silent: true }), false],
    ['digest type → never re-digested', { enabled: true }, notif({ type: 'refresh.digest' }), false],
    ['error breaks out when configured', { enabled: true, breakOutErrors: true }, notif({ severity: 'error' }), false],
    ['error is digested when break-out is off', { enabled: true, breakOutErrors: false }, notif({ severity: 'error' }), true],
    ['ordinary deliverable event is digested', { enabled: true, breakOutErrors: true }, notif(), true],
  ] as const)('%s', (_name, digestPatch, n, expected) => {
    const base = defaultNotificationPreferences();
    const prefs = { ...base, digest: { ...base.digest, ...digestPatch } };
    expect(shouldDigest(prefs, n)).toBe(expected);
  });

  it('does not digest an event the preferences would not deliver', () => {
    const base = defaultNotificationPreferences();
    const off = withCategory(base, 'refresh', { enabled: false });
    expect(shouldDigest(off, notif())).toBe(false);
  });
});
