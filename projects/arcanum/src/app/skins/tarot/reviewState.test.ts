// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { FIXTURE_PR } from '../fixturePR';
import { REVIEW_STATE_IDS, REVIEW_STATES, reviewStateOf } from './reviewState';

describe('reviewStateOf', () => {
  it.each([
    [true, 'fail', 'CHANGES_REQUESTED', 'draft'],
    [false, 'fail', 'APPROVED', 'failing'],
    [false, 'fail', 'CHANGES_REQUESTED', 'failing'],
    [false, 'pass', 'CHANGES_REQUESTED', 'changes'],
    [false, 'pass', 'APPROVED', 'ready'],
    [false, 'pending', 'APPROVED', 'awaiting'],
    [false, '', 'APPROVED', 'awaiting'],
    [false, 'pass', 'REVIEW_REQUIRED', 'awaiting'],
    [false, '', '', 'awaiting'],
  ])('draft %s, checks "%s", review "%s" is %s', (isDraft, checkStatus, reviewDecision, state) => {
    expect(reviewStateOf({ ...FIXTURE_PR, isDraft, checkStatus, reviewDecision })).toBe(state);
  });

  it('lists every state in chip order', () => {
    expect(REVIEW_STATE_IDS.map((id) => REVIEW_STATES[id].label)).toEqual([
      'Draft',
      'Checks failing',
      'Changes requested',
      'Ready to merge',
      'Awaiting review',
    ]);
  });
});
