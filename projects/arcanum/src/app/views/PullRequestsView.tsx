import { useState, useEffect, useCallback, useMemo } from 'react';
import { GitPullRequest, Check, Loader2, Bot, RefreshCw, EyeOff } from 'lucide-react';
import { api, type SearchPRInfo, type BulkPRTarget, type PRDisplayFields, type PRLayout } from '../api/client';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useShell, useTopbar } from '../shell/ShellContext';
import { PRGroup, isDependabotPR } from '../components/pr/PRRows';
import { toast } from 'sonner';
import { TOOLBAR_ICON, toolbarIconButton } from '../lib/controls';

const HIDE_FAILING_KEY = 'arcanum-pr-hide-failing';

/**
 * Pull Requests destination: the former PRPane rendered full-page in the shell
 * content area. The Sheet chrome and the per-repo auto-open filter coupling are
 * removed; filtering uses the shared topbar search query.
 */
export function PullRequestsView() {
  const [prs, setPrs] = useState<SearchPRInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [selectedPRs, setSelectedPRs] = useState<Set<string>>(new Set());
  const [bulkLoading, setBulkLoading] = useState(false);
  const [hideFailing, setHideFailing] = useState(() =>
    localStorage.getItem(HIDE_FAILING_KEY) === 'true',
  );
  const [showDependabotOnly, setShowDependabotOnly] = useState(false);
  const [displayFields, setDisplayFields] = useState<PRDisplayFields | undefined>(undefined);
  const [expandedView, setExpandedView] = useState(false);
  const [layout, setLayout] = useState<PRLayout>('current');

  const fetchPRs = useCallback(async (refresh?: boolean) => {
    setLoading(true);
    setError('');
    try {
      const result = await api.listAssignedPRs(refresh);
      setPrs(result.prs ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load PRs');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchPRs();
    api.getConfig().then(cfg => {
      if (cfg.pr_display) setDisplayFields(cfg.pr_display);
      if (cfg.pr_expanded_view !== undefined) setExpandedView(cfg.pr_expanded_view);
      if (cfg.pr_layout) setLayout(cfg.pr_layout);
    }).catch(() => {});
  }, [fetchPRs]);

  useLiveRefresh(
    ['refresh.pr.complete'],
    () => { void fetchPRs(); },
    { debounceMs: 300, visibilityGated: true },
  );

  const { searchQuery } = useShell();

  const filteredPRs = useMemo(() => {
    let result = prs;
    if (hideFailing) result = result.filter(pr => pr.checkStatus !== 'fail');
    if (showDependabotOnly) result = result.filter(isDependabotPR);
    if (searchQuery.trim()) {
      const q = searchQuery.toLowerCase();
      result = result.filter(pr =>
        pr.title.toLowerCase().includes(q) ||
        pr.repoFullName.toLowerCase().includes(q) ||
        pr.author.toLowerCase().includes(q) ||
        pr.headBranch.toLowerCase().includes(q) ||
        `#${pr.number}`.includes(q),
      );
    }
    return result;
  }, [prs, searchQuery, hideFailing, showDependabotOnly]);

  // Publish the live count as the topbar subtitle.
  useTopbar(
    useMemo(
      () => ({ subtitle: loading ? undefined : `${filteredPRs.length} open`, showSearch: true, searchPlaceholder: 'Filter PRs…' }),
      [loading, filteredPRs.length],
    ),
  );

  const groupedPRs = useMemo(() => {
    const groups = new Map<string, SearchPRInfo[]>();
    for (const pr of filteredPRs) {
      const existing = groups.get(pr.repoFullName) ?? [];
      existing.push(pr);
      groups.set(pr.repoFullName, existing);
    }
    return groups;
  }, [filteredPRs]);

  const prKey = (pr: SearchPRInfo) => `${pr.repoFullName}#${pr.number}`;

  const toggleSelection = (pr: SearchPRInfo) => {
    setSelectedPRs(prev => {
      const next = new Set(prev);
      const key = prKey(pr);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const handleBulkAction = async (action: 'auto-approve' | 'auto-complete') => {
    const targets: BulkPRTarget[] = filteredPRs
      .filter(pr => selectedPRs.has(prKey(pr)))
      .map(pr => ({ number: pr.number, repo: pr.repoFullName }));

    if (targets.length === 0) return;

    setBulkLoading(true);
    try {
      const result = await api.bulkPRAction(action, targets);
      const succeeded = result.results.filter(r => r.ok).length;
      const failed = result.results.filter(r => !r.ok).length;

      if (failed > 0) {
        toast.warning(`${succeeded} succeeded, ${failed} failed`);
      } else {
        toast.success(`${action === 'auto-approve' ? 'Approved' : 'Auto-merge set for'} ${succeeded} PR${succeeded === 1 ? '' : 's'}`);
      }

      setSelectedPRs(new Set());
      fetchPRs();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Bulk action failed');
    } finally {
      setBulkLoading(false);
    }
  };

  const toggleHideFailing = () => {
    const next = !hideFailing;
    setHideFailing(next);
    localStorage.setItem(HIDE_FAILING_KEY, String(next));
  };

  const toggleDependabotOnly = () => {
    const next = !showDependabotOnly;
    setShowDependabotOnly(next);
    if (next) {
      setSelectedPRs(new Set(prs.filter(pr => isDependabotPR(pr) && pr.checkStatus === 'pass').map(prKey)));
    } else {
      setSelectedPRs(new Set());
    }
  };

  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex items-center justify-end gap-2 px-4 py-2 border-b border-[var(--arc-border)]">
        <button
          onClick={toggleHideFailing}
          className={toolbarIconButton(hideFailing)}
          aria-pressed={hideFailing}
          aria-label={hideFailing ? 'Show failing pull requests' : 'Hide failing pull requests'}
          title={hideFailing ? 'Showing only passing PRs' : 'Hide failing PRs'}
        >
          <EyeOff className={TOOLBAR_ICON} />
        </button>
        <button
          onClick={() => fetchPRs(true)}
          disabled={loading}
          className={toolbarIconButton()}
          aria-label="Refresh pull requests"
          title="Refresh (force)"
        >
          <RefreshCw className={`${TOOLBAR_ICON} ${loading ? 'animate-spin' : ''}`} />
        </button>
      </div>

      {prs.some(isDependabotPR) && (
        <div className="px-4 py-2 border-b border-[var(--arc-border)] flex items-center gap-2 flex-wrap">
          <button
            onClick={toggleDependabotOnly}
            className={`text-[10px] px-2 py-1 rounded border transition-colors ${
              showDependabotOnly
                ? 'bg-[var(--arc-accent-blue)]/15 border-[var(--arc-accent-blue)]/40 text-[var(--arc-accent-blue)]'
                : 'bg-[var(--arc-bg-surface)] border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)] hover:border-[var(--arc-accent-cyan)]'
            }`}
          >
            <Bot className="w-3 h-3 inline mr-1" />
            Dependabot only
          </button>
          {selectedPRs.size > 0 && (
            <>
              <button
                onClick={() => handleBulkAction('auto-approve')}
                disabled={bulkLoading}
                className="text-[10px] px-2 py-1 rounded bg-[var(--arc-accent-green)]/10 border border-[var(--arc-accent-green)]/30 text-[var(--arc-accent-green)] hover:bg-[var(--arc-accent-green)]/20 transition-colors disabled:opacity-50"
              >
                {bulkLoading ? <Loader2 className="w-3 h-3 inline mr-1 animate-spin" /> : <Check className="w-3 h-3 inline mr-1" />}
                Approve ({selectedPRs.size})
              </button>
              <button
                onClick={() => handleBulkAction('auto-complete')}
                disabled={bulkLoading}
                className="text-[10px] px-2 py-1 rounded bg-[var(--arc-accent-blue)]/10 border border-[var(--arc-accent-blue)]/30 text-[var(--arc-accent-blue)] hover:bg-[var(--arc-accent-blue)]/20 transition-colors disabled:opacity-50"
              >
                {bulkLoading ? <Loader2 className="w-3 h-3 inline mr-1 animate-spin" /> : <GitPullRequest className="w-3 h-3 inline mr-1" />}
                Auto-merge ({selectedPRs.size})
              </button>
            </>
          )}
        </div>
      )}

      <div className="flex-1 overflow-y-auto">
        {loading && prs.length === 0 && (
          // Implicit role="status" via <output> — see RepoGridSkeleton.
          <output aria-label="Loading pull requests" className="block">
            {Array.from({ length: 6 }, (_, i) => (
              // Mirrors the real row grid below, so the layout doesn't jump when
              // the data lands.
              <div key={i} className="grid grid-cols-[16px_92px_1fr_auto] gap-3 items-center px-4 py-2.5 border-b border-[var(--arc-border)]/40">
                <div className="arc-skeleton h-3 w-3 rounded-full" />
                <div className="arc-skeleton h-3 w-16" />
                <div className="arc-skeleton h-3" style={{ width: `${58 + ((i * 13) % 34)}%` }} />
                <div className="arc-skeleton h-3 w-24" />
              </div>
            ))}
          </output>
        )}

        {error && (
          <div className="px-4 py-6 text-center">
            <p className="text-xs text-[var(--arc-accent-red)]">{error}</p>
            <button onClick={() => fetchPRs()} className="mt-2 text-xs text-[var(--arc-accent-cyan)] hover:underline">
              Retry
            </button>
          </div>
        )}

        {!loading && !error && filteredPRs.length === 0 && (
          <div className="px-4 py-8 text-center">
            <GitPullRequest className="w-8 h-8 mx-auto mb-2 text-[var(--arc-text-muted)]" />
            <p className="text-xs text-[var(--arc-text-tertiary)]">
              {prs.length > 0 ? 'No PRs match your search' : 'No open PRs assigned to you'}
            </p>
          </div>
        )}

        {!error && Array.from(groupedPRs.entries()).map(([repoName, repoPRs]) => (
          <PRGroup
            key={repoName}
            repoName={repoName}
            prs={repoPRs}
            layout={layout}
            displayFields={displayFields}
            expandedView={expandedView}
            isSelected={(pr) => selectedPRs.has(prKey(pr))}
            onToggle={toggleSelection}
          />
        ))}
      </div>
    </div>
  );
}
