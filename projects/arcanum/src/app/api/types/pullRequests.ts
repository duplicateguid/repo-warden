export interface PRInfo {
  number: number;
  title: string;
  state: string;
  url: string;
  reviewDecision: string;
  checkStatus: string;
  headBranch: string;
  isDraft: boolean;
  createdAt: string;
  additions: number;
  deletions: number;
  baseBranch: string;
}

/** The cached answer for the branch checked out in a repository; `pr` is null when it has no open pull request. */
export interface PRBadgeEntry {
  branch: string;
  pr: PRInfo | null;
}

/** Keyed by repository ID. A repository that is absent has no cached answer. */
export type PRBadges = Record<string, PRBadgeEntry>;

export interface SearchPRInfo extends PRInfo {
  repoFullName: string;
  author: string;
  labels: string[];
  role: 'reviewer' | 'assignee' | 'author';
  isTracked: boolean;
  bodySnippet: string;
}

export interface BulkPRTarget {
  number: number;
  repo: string;
}

export interface BulkPRResult {
  repo: string;
  number: number;
  ok: boolean;
  error?: string;
}
