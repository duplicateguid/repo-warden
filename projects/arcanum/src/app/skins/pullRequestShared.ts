/** What the Pull Requests presenters of the skins share: wording and grouping. */
import type { SearchPRInfo } from '../api/client';

export const PR_TEXT = {
  hideFailing: 'Hide failing pull requests',
  showFailing: 'Show failing pull requests',
  hideFailingHint: 'Hide failing PRs',
  showingPassingHint: 'Showing only passing PRs',
  refresh: 'Refresh pull requests',
  refreshHint: 'Refresh (force)',
  dependabotOnly: 'Dependabot only',
  approve: 'Approve',
  autoMerge: 'Auto-merge',
  retry: 'Retry',
  noMatch: 'No PRs match your search',
  none: 'No open PRs assigned to you',
} as const;

/** Pull requests keyed by `keyOf`, keys in order of first appearance. */
export function groupPRs(prs: readonly SearchPRInfo[], keyOf: (pr: SearchPRInfo) => string): Map<string, SearchPRInfo[]> {
  const groups = new Map<string, SearchPRInfo[]>();
  for (const pr of prs) {
    const key = keyOf(pr);
    const existing = groups.get(key) ?? [];
    existing.push(pr);
    groups.set(key, existing);
  }
  return groups;
}
