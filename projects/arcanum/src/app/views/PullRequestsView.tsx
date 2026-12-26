import { useMemo } from 'react';
import { useShell, useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { PRListSkeleton } from '../components/pr/PRListSkeleton';
import { usePullRequests } from './usePullRequests';

/**
 * Pull Requests destination: the former PRPane rendered full-page in the shell
 * content area. The Sheet chrome and the per-repo auto-open filter coupling are
 * removed; filtering uses the shared topbar search query. The active skin draws
 * the list.
 */
export function PullRequestsView() {
  const { searchQuery } = useShell();
  const list = usePullRequests(searchQuery);
  const { loading } = list;
  const shown = list.prs.length;

  // Publish the live count as the topbar subtitle.
  useTopbar(
    useMemo(
      () => ({ subtitle: loading ? undefined : `${shown} open`, showSearch: true, searchPlaceholder: 'Filter PRs…' }),
      [loading, shown],
    ),
  );

  return <SkinSlot name="pullRequestList" fallback={<PRListSkeleton />} {...list} />;
}
