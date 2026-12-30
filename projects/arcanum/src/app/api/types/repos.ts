import type { RepoInfo, RepoSummary } from '../generated/repos';

export type { TerminalRequest, TerminalResponse } from '../generated/familiars';
export type {
  AmendResponse,
  DocsState,
  DocsStatus,
  RebaseAssistJob,
  RebaseAssistResponse,
  RefreshStatus,
  RepoLabel,
  RepoSyncRequest,
  RepoStatus,
  ScanResult,
  SyncResponse,
  SyncBlock,
  SyncBlockReason,
  SyncResult,
} from '../generated/repos';

/** A repository. Only the repository list sends the fields of `RepoSummary`. */
export interface Repository extends RepoInfo, Partial<RepoSummary> {}
