import type { SearchPRInfo } from '../api/client';
import { FIXTURE_REPO } from './fixtureRepo';

/** A pull request against the fixture repository, to render skin presenters with in tests. */
export const FIXTURE_PR: SearchPRInfo = {
  number: 1,
  title: 'feat: fixture',
  state: 'open',
  url: 'https://example.com/1',
  reviewDecision: 'REVIEW_REQUIRED',
  checkStatus: 'pass',
  headBranch: 'feat/fixture',
  isDraft: false,
  createdAt: '2026-01-01T00:00:00Z',
  additions: 1,
  deletions: 1,
  baseBranch: 'main',
  repoFullName: FIXTURE_REPO.name,
  author: 'you',
  labels: [],
  role: 'author',
  isTracked: true,
  bodySnippet: 'A fixture pull request.',
};
