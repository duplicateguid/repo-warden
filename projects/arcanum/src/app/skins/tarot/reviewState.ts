/** Where a pull request stands in review, derived from what the search returns. */
import type { SearchPRInfo } from '../../api/client';

export type ReviewState = 'draft' | 'failing' | 'changes' | 'ready' | 'awaiting';

/** In the order chips and state groups are shown. */
export const REVIEW_STATES: Record<ReviewState, { label: string; ink: string }> = {
  draft: { label: 'Draft', ink: 'text-[var(--arc-accent-purple)]' },
  failing: { label: 'Checks failing', ink: 'text-[var(--arc-accent-red)]' },
  changes: { label: 'Changes requested', ink: 'text-[var(--arc-accent-orange)]' },
  ready: { label: 'Ready to merge', ink: 'text-[var(--arc-accent-green)]' },
  awaiting: { label: 'Awaiting review', ink: 'text-[var(--arc-accent-cyan)]' },
};
export const REVIEW_STATE_IDS = Object.keys(REVIEW_STATES) as ReviewState[];

/**
 * The first that applies of draft, failing checks, changes requested and ready to
 * merge (approved with passing checks); otherwise the pull request awaits review.
 */
export function reviewStateOf({ isDraft, checkStatus, reviewDecision }: SearchPRInfo): ReviewState {
  if (isDraft) return 'draft';
  if (checkStatus === 'fail') return 'failing';
  if (reviewDecision === 'CHANGES_REQUESTED') return 'changes';
  return reviewDecision === 'APPROVED' && checkStatus === 'pass' ? 'ready' : 'awaiting';
}
