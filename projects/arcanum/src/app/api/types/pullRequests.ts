import type { PRBadgesResponse } from '../generated/pullRequests';

export type {
  BulkPRActionResponse,
  BulkPRResult,
  BulkPRTarget,
  PRBadgeEntry,
  PRBadgesResponse,
  PRInfo,
  PRListResponse,
  SearchPRInfo,
} from '../generated/pullRequests';

/** Keyed by repository ID. A repository that is absent has no cached answer. */
export type PRBadges = PRBadgesResponse['badges'];
