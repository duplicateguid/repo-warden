// @vitest-environment node
import { describe, expect, it } from 'vitest';
import { toast } from 'sonner';

import type { NotificationData, NotificationPreferences } from '../lib/notification-types';
import { defaultNotificationPreferences } from '../lib/notification-types';
import {
  collapsesWithPreviousToast,
  notificationDisplay,
  notificationPassesPreferences,
  shouldShowBrowserNotification,
  shouldShowToast,
  toastFnForSeverity,
} from './useNotificationAlerts';
import { parseNotificationSocketMessage, visibleNotificationFromMessage } from './useNotificationSocket';
import { visibleNotifications } from './useNotificationStore';

function prefs(overrides: Partial<NotificationPreferences> = {}): NotificationPreferences {
  return { ...defaultNotificationPreferences(), ...overrides };
}

const defaultPrefs: NotificationPreferences = prefs({
  // Disable digest so per-event toasts are the path under test here.
  digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
});

const mutedNotificationType = 'refresh.complete';
function notification(overrides: Partial<NotificationData> = {}): NotificationData {
  return {
    id: 'n1',
    type: 'refresh.complete',
    severity: 'info',
    title: 'Refresh finished',
    detail: 'Repository refreshed',
    timestamp: '2026-06-27T00:00:00.000Z',
    read: false,
    ...overrides,
  };
}

describe('toastFnForSeverity', () => {
  it('maps error severity to toast.error', () => {
    expect(toastFnForSeverity('error')).toBe(toast.error);
  });

  it('maps warning severity to toast.warning', () => {
    expect(toastFnForSeverity('warning')).toBe(toast.warning);
  });

  it('maps success severity to toast.success', () => {
    expect(toastFnForSeverity('success')).toBe(toast.success);
  });

  it('maps info severity to toast.info', () => {
    expect(toastFnForSeverity('info')).toBe(toast.info);
  });
});

describe('notification message helpers', () => {
  it.each([
    ['valid message', '{"type":"connected","data":null}', { type: 'connected', data: null }],
    ['malformed message', '{not-json', null],
  ] as const)('parses a %s', (_name, data, expected) => {
    expect(parseNotificationSocketMessage(data)).toEqual(expected);
  });

  it.each([
    ['non-notification message', { type: 'connected', data: null }, null],
    ['null notification payload', { type: 'notification', data: null }, null],
    ['non-object notification payload', { type: 'notification', data: 'malformed' }, null],
    ['silent notification', { type: 'notification', data: notification({ silent: true }) }, null],
    ['visible notification', { type: 'notification', data: notification({ id: 'visible' }) }, notification({ id: 'visible' })],
  ] as const)('extracts a %s', (_name, msg, expected) => {
    expect(visibleNotificationFromMessage(msg)).toEqual(expected);
  });

  it.each([
    ['enabled matching prefs', defaultPrefs, true],
    ['disabled prefs', prefs({ enabled: false }), false],
    ['muted type', prefs({ mutedTypes: ['refresh.complete'] }), false],
    [
      'below minimum severity',
      prefs({
        categories: {
          ...defaultNotificationPreferences().categories,
          refresh: { enabled: true, minSeverity: 'error', includeSuccess: false, desktop: false },
        },
      }),
      false,
    ],
    [
      'category disabled',
      prefs({
        categories: {
          ...defaultNotificationPreferences().categories,
          refresh: { enabled: false, minSeverity: 'info', includeSuccess: true, desktop: false },
        },
      }),
      false,
    ],
  ] as const)('checks notification filters for %s', (_name, p, expected) => {
    expect(notificationPassesPreferences(notification(), p)).toBe(expected);
  });

  it.each([
    [
      'standard notification',
      notification({ title: 'Build done', detail: 'All tests passed' }),
      { title: 'Build done', body: 'All tests passed' },
    ],
  ] as const)('builds display text for a %s', (_name, notif, expected) => {
    expect(notificationDisplay(notif)).toEqual(expected);
  });

  it.each([
    ['panel closed and filters pass', defaultPrefs, notification(), false, true],
    ['panel open', defaultPrefs, notification(), true, false],
    ['filters fail', prefs({ enabled: false }), notification(), false, false],
    ['would be digested', prefs(), notification(), false, false],
    ['preferences have not loaded', null, notification(), false, true],
    ['preferences have not loaded but the panel is open', null, notification(), true, false],
  ] as const)('decides toast visibility when %s', (_name, p, notif, panelOpen, expected) => {
    expect(shouldShowToast(p, notif, panelOpen)).toBe(expected);
  });

  it.each([
    ['drops transient notifications', [notification({ id: 'a' }), notification({ id: 'b', transient: true })], defaultPrefs, ['a']],
    ['applies preferences once loaded', [notification({ id: 'a', type: mutedNotificationType })], prefs({ mutedTypes: [mutedNotificationType] }), []],
    ['keeps everything until preferences load', [notification({ id: 'a', type: mutedNotificationType }), notification({ id: 'b', transient: true })], null, ['a']],
  ] as const)('lists visible notifications and %s', (_name, notifs, p, expected) => {
    expect(visibleNotifications(notifs, p).map(n => n.id)).toEqual(expected);
  });

  it.each([
    ['no previous toast', defaultPrefs, notification({ repoId: 'r1' }), null, false],
    [
      'repeats previous toast',
      prefs({
        digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
      }),
      notification({ repoId: 'r1' }),
      { type: 'refresh.complete', repoId: 'r1' },
      true,
    ],
    [
      'different repo does not collapse',
      prefs({
        digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
      }),
      notification({ repoId: 'r2' }),
      { type: 'refresh.complete', repoId: 'r1' },
      false,
    ],
    [
      'collapse disabled',
      prefs({
        collapseRepeats: false,
        digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
      }),
      notification({ repoId: 'r1' }),
      { type: 'refresh.complete', repoId: 'r1' },
      false,
    ],
    ['preferences have not loaded', null, notification({ repoId: 'r1' }), { type: 'refresh.complete', repoId: 'r1' }, false],
    [
      'a second session is waiting in the same repo',
      defaultPrefs,
      notification({ type: 'session_waiting', repoId: 'r1' }),
      { type: 'session_waiting', repoId: 'r1' },
      false,
    ],
  ] as const)('folds burst repeats when %s', (_name, p, notif, last, expected) => {
    expect(collapsesWithPreviousToast(p, notif, last)).toBe(expected);
  });

  const desktopPrefs = (desktop: boolean): NotificationPreferences => prefs({
    desktopWhenHidden: false,
    digest: { enabled: false, window: '2m', breakOutErrors: true, includeDesktop: true },
    categories: {
      ...defaultNotificationPreferences().categories,
      refresh: { enabled: true, minSeverity: 'info', includeSuccess: true, desktop },
    },
  });

  it.each([
    ['all requirements pass', desktopPrefs(true), notification(), true, 'granted', true],
    ['filters fail', prefs({ enabled: false }), notification(), true, 'granted', false],
    ['category desktop off', desktopPrefs(false), notification(), true, 'granted', false],
    ['permission missing', desktopPrefs(true), notification(), true, 'denied', false],
    ['preferences have not loaded', null, notification(), true, 'granted', false],
  ] as const)('decides browser notification visibility when %s', (
    _name,
    p,
    notif,
    documentHidden,
    permission,
    expected,
  ) => {
    expect(shouldShowBrowserNotification(p, notif, documentHidden, permission)).toBe(expected);
  });
});

