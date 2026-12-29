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
 * The browser half of a rule implemented twice: here, and again in Go as
 * Preferences.ShouldPush / ShouldShowInInbox.
 *
 * Both halves are asserted against the SAME fixture, read from the Go package's
 * testdata rather than copied — a copy is just the same drift one directory
 * over. The original of this file carried the reason, and it is worth keeping
 * verbatim because it describes the exact failure this guards:
 *
 *   "Two implementations of one rule drift silently otherwise, which is exactly
 *    how the silent-event exclusion below came to be missing from this half."
 *
 * That is not hypothetical. It happened, it shipped, and it was found in
 * review rather than by a test — which is why the harness outlived the channel
 * model it was originally written against.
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

// Named for what it actually asserts. It used to say "push and inbox
// eligibility", which after the ADR 011 port would have claimed coverage of two
// predicates while evaluating one — the same "name asserting coverage that
// isn't there" this suite exists to catch.
//
// The client has exactly one live implementation of the delivery rule
// (shouldDeliver, reached from shouldShowToast and visibleNotifications), so
// that is the only seam where drift is possible. wantInbox is still asserted,
// on the Go side, by eligibility_symmetry_test.go against ShouldShowInInbox --
// the column is live, this half just stops cross-checking it.
describe('client delivery mirror matches the shared fixture', () => {
  const cases = loadCases();

  it('declares cases at all, so an unreadable fixture cannot pass vacuously', () => {
    expect(cases.length).toBeGreaterThan(0);
  });

  // Silent cases are skipped, and the reason is the point of this file.
  //
  // The client never evaluates a rule for transport: visibleNotificationFromMessage
  // drops silent envelopes before any preference decision, and the socket's
  // push/inbox flags are the server's answer. So there is no second
  // implementation of the transport rule to drift from, and asserting one here
  // would mean keeping a client function alive purely to be tested.
  //
  // For every non-silent notification the two server predicates and the client
  // mirror all reduce to the same question, so wantInbox is what shouldDeliver
  // must return. That is a real two-implementation seam: shouldDeliver is live
  // on this side, reached from shouldShowToast and visibleNotifications.
  it.each(cases.filter(c => !c.notification.silent).map(c => [c.name, c] as const))(
    '%s',
    (_name, tc) => {
      expect(shouldDeliver(tc.preferences, tc.notification)).toBe(tc.wantInbox);
    },
  );

  it('keeps no case where a notification is inboxed but unpushable', () => {
    // The OTHER direction of disagreement, deliberately absent.
    //
    // Under the channel model this was the headline case: an unsubscribed
    // channel was inbox:true, push:false — quietened but never erased. It
    // existed only because the inbox predicate ignored subscription state, the
    // "muting never destroys the audit trail" promise. ADR 011 makes muting a
    // routing decision taken before delivery, and that promise was consciously
    // released when it was adopted.
    //
    // So under ADR 011 the two decisions coincide for every non-transport
    // notification: verified exhaustively, push&&!inbox occurs 48 ways and
    // !push&&inbox occurs zero ways. This asserts that zero, because the way
    // this direction would come back is somebody restoring the audit-trail
    // behaviour inside the inbox predicate without realising they were
    // reinstating a contract the user released.
    expect(cases.some(c => !c.wantPush && c.wantInbox)).toBe(false);
  });

  it('keeps a case where push and inbox disagree', () => {
    // Transport: pushed so a pane can live-refresh, never inbox history. This
    // is contract 2's evidence — the reason the wire carries two fields rather
    // than one is that they are SUPPOSED to disagree, and this is the direction
    // in which ADR 011 still makes them.
    expect(cases.some(c => c.wantPush && !c.wantInbox)).toBe(true);
  });

  it('keeps a case that is positive on both, so a dead call path cannot pass', () => {
    // Without this, a mirror that returned false unconditionally would satisfy
    // every negative case in the fixture and look perfectly healthy.
    expect(cases.some(c => c.wantPush && c.wantInbox)).toBe(true);
  });
});
