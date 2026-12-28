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
