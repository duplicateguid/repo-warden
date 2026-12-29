import type { PRBadgeEntry } from '../generated/pullRequests';

export type { BulkPRResult, BulkPRTarget, PRBadgeEntry, PRInfo, SearchPRInfo } from '../generated/pullRequests';

/** Keyed by repository ID. A repository that is absent has no cached answer. */
export type PRBadges = Record<string, PRBadgeEntry>;
