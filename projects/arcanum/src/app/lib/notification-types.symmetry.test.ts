// @vitest-environment node
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';

import {
  shouldDeliver,
  type NotificationData,
  type NotificationPreferences,
} from './notification-types';

/**
 * The browser half of a rule implemented twice: here, and in Go as
 * Preferences.ShouldDeliver. Both are asserted against the same fixture, read from
 * the Go package's testdata rather than copied, so that they cannot drift.
 */
interface EligibilityCase {
  name: string;
  notification: NotificationData;
  preferences: NotificationPreferences;
  wantPush: boolean;
  wantInbox: boolean;
}

const FIXTURE = resolve(
  __dirname,
  '../../../internal/notification/testdata/inbox_eligibility_cases.json',
);

function loadCases(): EligibilityCase[] {
  const doc = JSON.parse(readFileSync(FIXTURE, 'utf8')) as { cases: EligibilityCase[] };
  return doc.cases;
}

// The client has one implementation of the delivery rule, shouldDeliver, so that is
// the only place where drift is possible, and all that this asserts. The Go side
// checks wantInbox against ShouldShowInInbox (eligibility_symmetry_test.go).
describe('client delivery mirror matches the shared fixture', () => {
  const cases = loadCases();

  it('declares cases at all, so an unreadable fixture cannot pass vacuously', () => {
    expect(cases.length).toBeGreaterThan(0);
  });

  // Silent cases are skipped: the client has no rule for transport that could drift.
  // visibleNotificationFromMessage drops silent envelopes before any preference
  // decision, and the push and inbox flags are the server's answer.
  //
  // For every other notification the two server predicates and shouldDeliver answer
  // the same question, so wantInbox is what shouldDeliver must return.
  it.each(cases.filter(c => !c.notification.silent).map(c => [c.name, c] as const))(
    '%s',
    (_name, tc) => {
      expect(shouldDeliver(tc.preferences, tc.notification)).toBe(tc.wantInbox);
    },
  );

  it('keeps no case where a notification is inboxed but unpushable', () => {
    // Inbox without push must not occur: muting a category keeps its events out of the
    // panel as well, by decision (ADR 011). It would come back if the inbox predicate
    // kept muted notifications as an audit trail.
    expect(cases.some(c => !c.wantPush && c.wantInbox)).toBe(false);
  });

  it('keeps a case where push and inbox disagree', () => {
    // Transport: pushed so a pane can refresh, never inbox history. It is the reason
    // why the envelope carries two fields rather than one.
    expect(cases.some(c => c.wantPush && !c.wantInbox)).toBe(true);
  });

  it('keeps a case that is positive on both, so a dead call path cannot pass', () => {
    // Without this, a mirror that returned false unconditionally would satisfy
    // every negative case in the fixture and look perfectly healthy.
    expect(cases.some(c => c.wantPush && c.wantInbox)).toBe(true);
  });
});
