import type { RefreshStatus } from '../api/client';

/** What the summary beside the repository grid is told. */
export interface DeckSummaryProps {
  repositoryCount: number;
  pinnedCount: number;
  refreshStatus: RefreshStatus | null;
}
