/** The words for a repository that cannot be synced, shared by the cards, the repository page and the toasts. */
import type { Repository, SyncBlock, SyncBlockReason } from '../api/client';
import { formatRelativeTime, REFRESH_AGE } from './relativeTime';

export const BLOCKED_LABEL = "Can't sync";

type BlockedRepo = Pick<Repository, 'branch' | 'status' | 'uncommittedChanges' | 'syncBlocked'>;

export interface SyncBlockText {
  /** What is wrong, e.g. "5 uncommitted changes". */
  headline: string;
  /** What to do about it. */
  action: string;
  /** Whether the files that stopped the sync are no longer changed, so that a sync clears the state. */
  gone: boolean;
  /** Since when, and on which branch if another one is checked out now. */
  since: string;
}

const files = (count: number) => (count === 1 ? '1 file' : `${count} files`);

const REASON_TEXT: Record<SyncBlockReason, { headline: (count: number) => string; action: string }> = {
  uncommitted: {
    headline: (count) => `${count} uncommitted ${count === 1 ? 'change' : 'changes'}`,
    action: 'Commit or discard, then sync',
  },
  'in-the-way': {
    headline: (count) => `${files(count)} in the way`,
    action: 'Move or delete, then sync',
  },
  hidden: {
    headline: (count) => `${files(count)} hidden from git`,
    action: 'Unhide, then sync',
  },
  partial: {
    headline: (count) => `${files(count)} half-updated`,
    action: 'Restore the files, then sync',
  },
};

const GONE = { headline: 'The changes are gone', action: 'Sync to clear this' };

/** Reasons whose files show up in the count of uncommitted changes. */
const COUNTED_REASONS: ReadonlySet<SyncBlockReason> = new Set(['uncommitted', 'partial']);

/** The count is 0 as well when the repository could not be read; that says nothing about the changes. */
function changesGone({ status, uncommittedChanges }: BlockedRepo, reason: SyncBlockReason): boolean {
  const known = status !== 'unreadable' && status !== 'missing';
  return known && uncommittedChanges === 0 && COUNTED_REASONS.has(reason);
}

function sinceText({ branch, since }: SyncBlock, currentBranch: string): string {
  const age = formatRelativeTime(since, { ...REFRESH_AGE, invalid: '' });
  return ['Blocked', age, branch && branch !== currentBranch ? `on ${branch}` : ''].filter(Boolean).join(' ');
}

/** What to say about a repository that cannot be synced; undefined for one that can. */
export function syncBlockText(repo: BlockedRepo): SyncBlockText | undefined {
  const block = repo.syncBlocked;
  if (!block) return undefined;
  const gone = changesGone(repo, block.reason);
  const { headline, action } = REASON_TEXT[block.reason];
  return {
    headline: gone ? GONE.headline : headline(block.fileCount),
    action: gone ? GONE.action : action,
    gone,
    since: sinceText(block, repo.branch),
  };
}

/** The first `limit` files, and how many more there are. */
export function firstFiles(block: SyncBlock, limit: number): { shown: string[]; more: number } {
  const shown = block.files.slice(0, limit);
  return { shown, more: Math.max(0, block.fileCount - shown.length) };
}

const NAMED_FILES = 3;

/** One line for a toast: "5 uncommitted changes: a.ts, b.ts, c.ts and 2 more". */
export function syncBlockSummary(block: SyncBlock): string {
  const { shown, more } = firstFiles(block, NAMED_FILES);
  const headline = REASON_TEXT[block.reason].headline(block.fileCount);
  if (shown.length === 0) return headline;
  return `${headline}: ${shown.join(', ')}${more > 0 ? ` and ${more} more` : ''}`;
}

/** What to do about a block that a sync has just reported. */
export function syncBlockAction(block: SyncBlock): string {
  return REASON_TEXT[block.reason].action;
}
