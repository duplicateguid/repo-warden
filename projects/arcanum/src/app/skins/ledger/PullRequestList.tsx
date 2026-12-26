import { GitPullRequest, Check, Loader2, Bot, RefreshCw, EyeOff } from 'lucide-react';
import { PRGroup } from '../../components/pr/PRRows';
import { PRListSkeleton } from '../../components/pr/PRListSkeleton';
import { TOOLBAR_ICON, toolbarIconButton } from '../../lib/controls';
import type { PullRequestListProps } from '../../views/usePullRequests';
import { groupPRs, offersBulkActions, PR_TEXT } from '../pullRequestShared';

type Props = Readonly<PullRequestListProps>;

function Toolbar({ hideFailing, onToggleHideFailing, loading, onRefresh }: Props) {
  return (
    <div className="flex items-center justify-end gap-2 px-4 py-2 border-b border-[var(--arc-border)]">
      <button
        onClick={onToggleHideFailing}
        className={toolbarIconButton(hideFailing)}
        aria-pressed={hideFailing}
        aria-label={hideFailing ? PR_TEXT.showFailing : PR_TEXT.hideFailing}
        title={hideFailing ? PR_TEXT.showingPassingHint : PR_TEXT.hideFailingHint}
      >
        <EyeOff className={TOOLBAR_ICON} />
      </button>
      <button
        onClick={onRefresh}
        disabled={loading}
        className={toolbarIconButton()}
        aria-label={PR_TEXT.refresh}
        title={PR_TEXT.refreshHint}
      >
        <RefreshCw className={`${TOOLBAR_ICON} ${loading ? 'animate-spin' : ''}`} />
      </button>
    </div>
  );
}

function DependabotBar({ hasDependabot, dependabotOnly, onToggleDependabotOnly, selectedCount, bulkLoading, onBulkAction }: Props) {
  return (
    <div className="px-4 py-2 border-b border-[var(--arc-border)] flex items-center gap-2 flex-wrap">
      <button
        onClick={onToggleDependabotOnly}
        className={`text-[10px] px-2 py-1 rounded border transition-colors ${
          dependabotOnly
            ? 'bg-[var(--arc-accent-blue)]/15 border-[var(--arc-accent-blue)]/40 text-[var(--arc-accent-blue)]'
            : 'bg-[var(--arc-bg-surface)] border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] hover:border-[var(--arc-accent-cyan)]'
        }`}
      >
        <Bot className="w-3 h-3 inline mr-1" />
        {PR_TEXT.dependabotOnly}
      </button>
      {offersBulkActions(hasDependabot, selectedCount) && (
        <>
          <button
            onClick={() => onBulkAction('auto-approve')}
            disabled={bulkLoading}
            className="text-[10px] px-2 py-1 rounded bg-[var(--arc-accent-green)]/10 border border-[var(--arc-accent-green)]/30 text-[var(--arc-accent-green)] hover:bg-[var(--arc-accent-green)]/20 transition-colors disabled:opacity-50"
          >
            {bulkLoading ? <Loader2 className="w-3 h-3 inline mr-1 animate-spin" /> : <Check className="w-3 h-3 inline mr-1" />}
            {PR_TEXT.approve} ({selectedCount})
          </button>
          <button
            onClick={() => onBulkAction('auto-complete')}
            disabled={bulkLoading}
            className="text-[10px] px-2 py-1 rounded bg-[var(--arc-accent-blue)]/10 border border-[var(--arc-accent-blue)]/30 text-[var(--arc-accent-blue)] hover:bg-[var(--arc-accent-blue)]/20 transition-colors disabled:opacity-50"
          >
            {bulkLoading ? <Loader2 className="w-3 h-3 inline mr-1 animate-spin" /> : <GitPullRequest className="w-3 h-3 inline mr-1" />}
            {PR_TEXT.autoMerge} ({selectedCount})
          </button>
        </>
      )}
    </div>
  );
}

function ListBody({ prs, totalCount, loading, error, onRetry, layout, displayFields, expandedView, isSelected, onToggle }: Props) {
  return (
    <div className="flex-1 overflow-y-auto">
      {loading && totalCount === 0 && <PRListSkeleton />}

      {error && (
        <div className="px-4 py-6 text-center">
          <p className="text-xs text-[var(--arc-accent-red)]">{error}</p>
          <button onClick={onRetry} className="mt-2 text-xs text-[var(--arc-accent-cyan)] hover:underline">
            {PR_TEXT.retry}
          </button>
        </div>
      )}

      {!loading && !error && prs.length === 0 && (
        <div className="px-4 py-8 text-center">
          <GitPullRequest className="w-8 h-8 mx-auto mb-2 text-[var(--arc-text-muted)]" />
          <p className="text-xs text-[var(--arc-text-tertiary)]">
            {totalCount > 0 ? PR_TEXT.noMatch : PR_TEXT.none}
          </p>
        </div>
      )}

      {!error && Array.from(groupPRs(prs, (pr) => pr.repoFullName)).map(([repoName, repoPRs]) => (
        <PRGroup
          key={repoName}
          repoName={repoName}
          prs={repoPRs}
          layout={layout}
          displayFields={displayFields}
          expandedView={expandedView}
          isSelected={isSelected}
          onToggle={onToggle}
        />
      ))}
    </div>
  );
}

/** The Ledger pull request list: rows grouped by repository in the configured layout. */
export function PullRequestList(props: Props) {
  return (
    <div className="flex flex-col h-full min-h-0">
      <Toolbar {...props} />
      {props.hasDependabot && <DependabotBar {...props} />}
      <ListBody {...props} />
    </div>
  );
}
