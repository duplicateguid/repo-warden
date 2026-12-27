import { useState, useEffect, useCallback, Component, lazy, Suspense, type ErrorInfo, type ReactNode } from 'react';
import { Copy, Check, GitBranch, GitCommit, Clock, Upload, Download, AlertCircle, CheckCircle, Loader2, RotateCcw, GitMerge, Trash2, Eraser, LayoutDashboard, Terminal as TerminalIcon, Rocket, ShieldCheck, Tag, Award } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { SecondaryNavItem } from '../shell/SecondaryRail';
import { ShellRail } from '../shell/skinnedNav';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import type { Repository, WorktreeInfo } from './RepoCard';
import { api, type PruneResponse } from '../api/client';
import { isPrunableWorktree, isSelectableWorktree, WORKTREES_LABEL, WorktreesTable, worktreeLabel, type WorktreeRow } from './familiar/WorktreesTable';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { openSession, openTerminal } from '../views/useFamiliarActions';
import { FAMILIAR_LIVE_EVENTS, PRUNE_IGNORED_FILES } from '../lib/familiar-constants';
import { Checkbox } from './Checkbox';
import { toast } from 'sonner';
import { ACHIEVEMENTS_TAB } from '../lib/achievements';
import { GolemStatsPanel } from './GolemStatsPanel';
import { RepoAchievementsTab } from './RepoAchievementsTab';
import { ACHIEVEMENTS_TITLE } from '../skins/golemParts';
import { useSkin } from '../skins/useSkin';
import { RepoLabelEditor } from './RepoLabelEditor';
import { tarotTitle } from './RepoCardTarot';
import { GolemOpsTab } from './GolemOpsTab';
import { SecurityTab } from './security/SecurityTab';
import { ACCENT_FILL, ACCENT_HOVER_FILL, ACTION_INK, accentAction } from '../lib/controls';
import { branchWebUrl } from '../lib/branchWebUrl';

const XTerminal = lazy(() => import('./XTerminal'));


interface RepoDetailContentProps {
  repo: Repository;
  activeTab: string;
  onTabChange: (tab: string) => void;
  initialCommand?: string;
  commandKey?: number;
  /** Whether the Achievements aspect is on. */
  achievementsEnabled?: boolean;
}

function CopyButton({ text }: Readonly<{ text: string }>) {
  const [copied, setCopied] = useState(false);

  const copy = () => {
    navigator.clipboard.writeText(text);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <button onClick={copy} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors" title="Copy">
      {copied ? <Check className="w-3 h-3 text-[var(--arc-accent-green)]" /> : <Copy className="w-3 h-3" />}
    </button>
  );
}

const statusIcons: Record<string, typeof CheckCircle> = {
  clean: CheckCircle,
  uncommitted: AlertCircle,
  ahead: Upload,
  behind: Download,
  diverged: GitBranch,
  conflict: AlertCircle,
};

const statusColors: Record<string, string> = {
  clean: 'text-[var(--arc-accent-green)]',
  uncommitted: 'text-[var(--arc-accent-gold)]',
  ahead: 'text-[var(--arc-accent-cyan)]',
  behind: 'text-[var(--arc-accent-blue)]',
  diverged: 'text-[var(--arc-accent-purple)]',
  conflict: 'text-[var(--arc-accent-red)]',
};

/** One value of the overview summary strip; the field name is its only label. */
function SummaryItem({ label, icon: Icon, iconClass, children }: Readonly<{
  label: string;
  icon: typeof CheckCircle;
  iconClass: string;
  children: ReactNode;
}>) {
  return (
    <div role="group" aria-label={label} title={label} className="flex items-center gap-1.5 min-w-0 max-w-full">
      <Icon className={`w-3.5 h-3.5 shrink-0 ${iconClass}`} />
      {children}
    </div>
  );
}

function BranchName({ repo }: Readonly<{ repo: Repository }>) {
  const href = branchWebUrl(repo.remoteUrl, repo.branch);
  const className = 'truncate text-[var(--arc-text-primary)]';
  if (!href) return <span className={className}>{repo.branch}</span>;
  return (
    <a href={href} target="_blank" rel="noopener noreferrer" className={`${className} underline underline-offset-2 hover:text-[var(--arc-accent-cyan)] transition-colors`}>
      {repo.branch}
    </a>
  );
}

function OverviewSummary({ repo }: Readonly<{ repo: Repository }>) {
  const statusColor = statusColors[repo.status] || 'text-[var(--arc-text-muted)]';
  return (
    <div className="space-y-1.5 text-xs">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <SummaryItem label="Branch" icon={GitBranch} iconClass="text-[var(--arc-accent-purple)]">
          <BranchName repo={repo} />
        </SummaryItem>
        <SummaryItem label="Status" icon={statusIcons[repo.status] || AlertCircle} iconClass={statusColor}>
          <span className={`capitalize ${statusColor}`}>{repo.status}</span>
        </SummaryItem>
        <SummaryItem label="Version" icon={Tag} iconClass="text-[var(--arc-accent-purple)]">
          <span className={`font-mono ${repo.version ? 'text-[var(--arc-text-primary)]' : 'text-[var(--arc-text-muted)]'}`}>
            {repo.version ? `v${repo.version}` : '—'}
          </span>
        </SummaryItem>
        <SummaryItem label="Last commit" icon={GitCommit} iconClass="text-[var(--arc-accent-blue)]">
          <span className="text-[var(--arc-text-secondary)]">{repo.lastCommit}</span>
        </SummaryItem>
        <SummaryItem label="Last pull" icon={Clock} iconClass="text-[var(--arc-accent-blue)]">
          <span className="text-[var(--arc-text-secondary)]">pulled {repo.lastPull}</span>
        </SummaryItem>
      </div>
      <div className="flex items-center gap-2">
        <span className="text-[var(--arc-text-secondary)] truncate flex-1 min-w-0 font-mono" title={repo.path}>{repo.path}</span>
        <CopyButton text={repo.path} />
      </div>
    </div>
  );
}

function hasPendingWork(repo: Repository): boolean {
  return repo.ahead > 0 || repo.behind > 0 || repo.uncommittedChanges > 0;
}

export function OverviewTab({ repo, achievementsEnabled = false }: Readonly<{ repo: Repository; achievementsEnabled?: boolean }>) {
  const { cardStyle } = useSkin();
  return (
    <div className="space-y-4 p-4">
      {cardStyle === 'tarot' && (
        <RepoLabelEditor repoId={repo.id} repoName={repo.name} stateTitle={tarotTitle(repo.status, false, false)} />
      )}

      <OverviewSummary repo={repo} />

      {/* Pending work */}
      {hasPendingWork(repo) && (
        <div className="grid grid-cols-2 gap-3">
          {repo.ahead > 0 && (
            <div className="bg-[var(--arc-accent-cyan)]/10 border border-[var(--arc-accent-cyan)]/30 rounded-sm p-2">
              <span className="text-[10px] uppercase tracking-wider text-[var(--arc-accent-cyan)]">Ahead</span>
              <span className="text-sm text-[var(--arc-accent-cyan)] block mt-0.5">{repo.ahead} commit{repo.ahead > 1 ? 's' : ''}</span>
            </div>
          )}
          {repo.behind > 0 && (
            <div className="bg-[var(--arc-accent-blue)]/10 border border-[var(--arc-accent-blue)]/30 rounded-sm p-2">
              <span className="text-[10px] uppercase tracking-wider text-[var(--arc-accent-blue)]">Behind</span>
              <span className="text-sm text-[var(--arc-accent-blue)] block mt-0.5">{repo.behind} commit{repo.behind > 1 ? 's' : ''}</span>
            </div>
          )}
          {repo.uncommittedChanges > 0 && (
            <div className="bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/30 rounded-sm p-2">
              <span className="text-[10px] uppercase tracking-wider text-[var(--arc-accent-gold)]">Uncommitted</span>
              <span className="text-sm text-[var(--arc-accent-gold)] block mt-0.5">{repo.uncommittedChanges} change{repo.uncommittedChanges > 1 ? 's' : ''}</span>
            </div>
          )}
        </div>
      )}

      {/* Quick actions */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium mb-2 block">Quick Actions</span>
        <div className="flex gap-2">
          <QuickActionButton
            label="Pull"
            icon={<Download className="w-3.5 h-3.5" />}
            onClick={() => { void api.pullRepo(repo.id).then(() => toast.success(`Pulled ${repo.name}`)).catch(e => toast.error(`Pull failed: ${e.message}`)); }}
            className="bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]"
          />
          <QuickActionButton
            label="Sync"
            icon={<RotateCcw className="w-3.5 h-3.5" />}
            onClick={() => { void api.syncRepo(repo.id).then(({ result }) => toast.success(`${repo.name}: ${result.detail}`)).catch(e => toast.error(`Sync failed: ${e.message}`)); }}
            className={`${ACCENT_FILL.cyan} ${ACCENT_HOVER_FILL.cyan} ${ACTION_INK}`}
          />
        </div>
      </div>

      <WorktreesSection repoId={repo.id} initial={repo.worktrees} />

      {repo.hasGolem && <GolemStatsPanel key={repo.id} repoId={repo.id} showAchievements={achievementsEnabled} />}
    </div>
  );
}

/** Whether removing the worktree needs `--force` (dirty, conflicted or locked). */
function worktreeNeedsForce(wt: WorktreeInfo): boolean {
  return wt.uncommittedChanges > 0 || wt.locked || wt.status === 'conflict';
}

/** Outcome of a bulk worktree removal. */
export type BulkWorktreeRemoval = {
  removed: number;
  failures: { path: string; label: string; message: string }[];
  /** The repo's worktree list after the last successful removal, if any. */
  worktrees: WorktreeRow[] | null;
};

/**
 * Removes worktrees one at a time: `git worktree remove` rewrites shared
 * metadata in the main repo, so parallel removals would race each other. A
 * failure never stops the rest, so one stubborn worktree cannot block a batch.
 */
export async function removeWorktreesInBulk(
  repoId: string,
  targets: WorktreeInfo[],
  force: boolean,
): Promise<BulkWorktreeRemoval> {
  const result: BulkWorktreeRemoval = { removed: 0, failures: [], worktrees: null };
  for (const wt of targets) {
    try {
      const { worktrees } = await api.removeWorktree(repoId, wt.path, force);
      result.worktrees = worktrees;
      result.removed++;
    } catch (e) {
      result.failures.push({ path: wt.path, label: worktreeLabel(wt), message: (e as Error).message });
    }
  }
  return result;
}

/** Confirmation copy for a bulk removal, spelling out what force will discard. */
export function bulkRemoveDescription(targets: WorktreeInfo[], force: boolean): string {
  const count = `${targets.length} ${targets.length === 1 ? 'worktree' : 'worktrees'}`;
  const risky = targets.filter(worktreeNeedsForce).length;
  if (force) {
    const loss = risky > 0
      ? ` ${risky} of them ${risky === 1 ? 'has' : 'have'} uncommitted changes or ${risky === 1 ? 'is' : 'are'} locked — that work will be permanently discarded.`
      : '';
    return `Force-remove ${count}?${loss} Branches are not deleted.`;
  }
  const skip = risky > 0
    ? ` ${risky} with uncommitted changes or a lock will be skipped — use Force remove for those.`
    : '';
  return `Remove ${count}?${skip} Branches are not deleted.`;
}

const WORKTREE_REFRESH_MS = 300;
const PRUNE_HINT = 'Remove the landed and orphaned worktrees; any with a live session is kept';

/** The selection less the worktrees that may not be selected; the same set when there are none. */
function withoutUnselectable(selected: ReadonlySet<string>, worktrees: ReadonlyArray<WorktreeRow>): ReadonlySet<string> {
  const barred = worktrees.filter((wt) => !isSelectableWorktree(wt) && selected.has(wt.path));
  if (barred.length === 0) return selected;
  const next = new Set(selected);
  for (const { path } of barred) next.delete(path);
  return next;
}

/** `Pruned 2, skipped 1`, or the plain words for a server that does not say what it did. */
function pruneSummary({ removed, skipped }: Partial<Pick<PruneResponse, 'removed' | 'skipped'>>): string {
  if (!removed || !skipped) return 'Pruned stale worktrees';
  return `Pruned ${removed.length}, skipped ${skipped.length}`;
}

/** The rows of the table: every linked worktree, and the main checkout while a session is in it. */
function shownWorktrees(worktrees: ReadonlyArray<WorktreeRow>): WorktreeRow[] {
  return worktrees.filter((wt) => !wt.isMain || Boolean(wt.session));
}

interface BulkBarProps {
  selected: number;
  allSelected: boolean;
  busy: boolean;
  onToggleAll: () => void;
  onRemove: (force: boolean) => void;
}

/** "Select all" and, once something is selected, the two bulk removals. */
function WorktreeBulkBar({ selected, allSelected, busy, onToggleAll, onRemove }: Readonly<BulkBarProps>) {
  return (
    <div className="flex items-center justify-between gap-2 mb-2 min-h-6">
      <label className="flex items-center gap-1.5 text-[11px] text-[var(--arc-text-secondary)] cursor-pointer">
        <Checkbox checked={allSelected} onChange={onToggleAll} disabled={busy} aria-label="Select all worktrees" />
        {selected > 0 ? `${selected} selected` : 'Select all'}
      </label>
      {selected > 0 && (
        <div className="flex items-center gap-1.5">
          <button
            onClick={() => onRemove(false)}
            disabled={busy}
            className={accentAction('orange', 'sm')}
            title="Remove the selected worktrees, skipping any with uncommitted changes or a lock"
          >
            {busy ? <Loader2 className="w-3 h-3 animate-spin" /> : <Trash2 className="w-3 h-3" />}
            Remove ({selected})
          </button>
          <button
            onClick={() => onRemove(true)}
            disabled={busy}
            className={accentAction('red', 'sm')}
            title="Force-remove the selected worktrees, discarding uncommitted changes and ignoring locks"
          >
            <Trash2 className="w-3 h-3" />
            Force remove ({selected})
          </button>
        </div>
      )}
    </div>
  );
}

function WorktreesSection({ repoId, initial }: Readonly<{ repoId: string; initial?: WorktreeInfo[] }>) {
  const [worktrees, setWorktrees] = useState<WorktreeRow[]>(initial ?? []);
  const [loading, setLoading] = useState(true);
  const [pendingPath, setPendingPath] = useState<string | null>(null);
  const [pruning, setPruning] = useState(false);
  const [selectedPaths, setSelectedPaths] = useState<ReadonlySet<string>>(new Set());
  const [bulkRemoving, setBulkRemoving] = useState(false);
  const [confirmDialog, confirm] = useConfirmDialog();

  const toggleSelected = useCallback(({ path }: WorktreeRow) => {
    setSelectedPaths((prev) => {
      const next = new Set(prev);
      if (!next.delete(path)) next.add(path);
      return next;
    });
  }, []);

  const load = useCallback(async () => {
    try {
      const { worktrees: wts } = await api.listWorktrees(repoId);
      setWorktrees(wts);
    } catch (e) {
      toast.error(`Failed to load worktrees: ${(e as Error).message}`);
    } finally {
      setLoading(false);
    }
  }, [repoId]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);
  // A session or a pull request fetch changes the rows; the table stays up while it reloads.
  useLiveRefresh(FAMILIAR_LIVE_EVENTS, () => void load(), { debounceMs: WORKTREE_REFRESH_MS, visibilityGated: true });

  // A worktree a session has moved into leaves the selection for good: it
  // must not come back selected once the session ends.
  useEffect(() => {
    setSelectedPaths((prev) => withoutUnselectable(prev, worktrees));
  }, [worktrees]);

  const removeWorktree = async (wt: WorktreeRow) => {
    const dirty = worktreeNeedsForce(wt);
    const detail = dirty
      ? ' This worktree has uncommitted changes or is locked and will be force-removed.'
      : '';
    const confirmed = await confirm({
      title: 'Remove Worktree',
      description: `Remove worktree "${worktreeLabel(wt)}" at ${wt.path}?${detail} The branch itself is not deleted.`,
      confirmLabel: 'Remove',
      variant: 'destructive',
    });
    if (!confirmed) return;
    setPendingPath(wt.path);
    try {
      const { worktrees: wts } = await api.removeWorktree(repoId, wt.path, dirty);
      setWorktrees(wts);
      toast.success(`Removed worktree ${worktreeLabel(wt)}`);
    } catch (e) {
      toast.error(`Remove failed: ${(e as Error).message}`);
    } finally {
      setPendingPath(null);
    }
  };

  const prune = async () => {
    const confirmed = await confirm({
      title: 'Prune Stale Worktrees',
      description:
        `Removes the landed worktrees (merged, with nothing uncommitted) and the orphaned ones (their branch or folder is gone). A worktree with a live agent session is never removed. ${PRUNE_IGNORED_FILES}`,
      confirmLabel: 'Prune',
    });
    if (!confirmed) return;
    setPruning(true);
    try {
      const response = await api.pruneWorktrees(repoId);
      setWorktrees(response.worktrees);
      toast.success(pruneSummary(response));
    } catch (e) {
      toast.error(`Prune failed: ${(e as Error).message}`);
    } finally {
      setPruning(false);
    }
  };

  // The main checkout is the repo itself, not a linked worktree: never selected, removed or counted.
  const linked = worktrees.filter((w) => !w.isMain);
  const shown = shownWorktrees(worktrees);
  // Selection is by path and outlives list refreshes, so only count what is
  // still there.
  // A worktree with a live session is never selected either, so no bulk removal reaches it.
  const selectable = linked.filter(isSelectableWorktree);
  const selected = selectable.filter((w) => selectedPaths.has(w.path));
  const allSelected = selectable.length > 0 && selected.length === selectable.length;

  const toggleSelectAll = () => {
    setSelectedPaths(allSelected ? new Set() : new Set(selectable.map((w) => w.path)));
  };

  const removeSelected = async (force: boolean) => {
    const targets = selected;
    if (targets.length === 0) return;
    const confirmed = await confirm({
      title: force ? 'Force Remove Worktrees' : 'Remove Worktrees',
      description: bulkRemoveDescription(targets, force),
      confirmLabel: force ? 'Force remove' : 'Remove',
      variant: 'destructive',
    });
    if (!confirmed) return;
    setBulkRemoving(true);
    try {
      const result = await removeWorktreesInBulk(repoId, targets, force);
      if (result.worktrees) setWorktrees(result.worktrees);
      // Keep only the failures selected so they can be retried (or forced).
      setSelectedPaths(new Set(result.failures.map((f) => f.path)));
      if (result.removed > 0) {
        toast.success(`Removed ${result.removed} ${result.removed === 1 ? 'worktree' : 'worktrees'}`);
      }
      if (result.failures.length > 0) {
        toast.error(`Failed to remove ${result.failures.length}: ${result.failures.map((f) => `${f.label} (${f.message})`).join('; ')}`);
      }
    } finally {
      setBulkRemoving(false);
    }
  };

  if (!loading && shown.length === 0) return null;

  const staleCount = linked.filter(isPrunableWorktree).length;
  const target = (worktree: WorktreeRow) => ({ repoId, worktree, session: worktree.session });

  return (
    <div className="border-t border-[var(--arc-border)] pt-4 mt-2">
      {confirmDialog}
      <div className="flex items-center justify-between mb-2">
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium flex items-center gap-1.5">
          <GitMerge className="w-3 h-3" /> {WORKTREES_LABEL}{linked.length > 0 ? ` · ${linked.length}` : ''}
        </span>
        <button onClick={prune} disabled={pruning || bulkRemoving} className={accentAction('orange', 'sm')} title={PRUNE_HINT}>
          {pruning ? <Loader2 className="w-3 h-3 animate-spin" /> : <Eraser className="w-3 h-3" />}
          Prune stale{staleCount > 0 ? ` (${staleCount})` : ''}
        </button>
      </div>
      {loading ? (
        <div className="flex items-center gap-2 text-xs text-[var(--arc-text-muted)] py-2">
          <Loader2 className="w-3.5 h-3.5 animate-spin" /> Loading worktrees…
        </div>
      ) : (
        <>
          {selectable.length > 0 && (
            <WorktreeBulkBar
              selected={selected.length}
              allSelected={allSelected}
              busy={bulkRemoving}
              onToggleAll={toggleSelectAll}
              onRemove={(force) => void removeSelected(force)}
            />
          )}
          <WorktreesTable
            rows={shown}
            isSelected={(wt) => isSelectableWorktree(wt) && selectedPaths.has(wt.path)}
            isPending={(wt) => pendingPath === wt.path || (bulkRemoving && selectedPaths.has(wt.path))}
            onToggleSelected={toggleSelected}
            onOpenTerminal={(wt) => void openTerminal(target(wt))}
            onOpenSession={(wt) => void openSession(target(wt))}
            onRemove={(wt) => void removeWorktree(wt)}
          />
        </>
      )}
    </div>
  );
}

function QuickActionButton({ label, icon, onClick, className }: Readonly<{ label: string; icon: React.ReactNode; onClick: () => void | Promise<void>; className: string }>) {
  const [loading, setLoading] = useState(false);

  const handle = async () => {
    setLoading(true);
    try {
      await onClick();
    } finally {
      setLoading(false);
    }
  };

  return (
    <button
      onClick={handle}
      disabled={loading}
      className={`flex items-center gap-1.5 px-3 py-1.5 rounded-sm text-xs transition-all disabled:opacity-50 ${className}`}
    >
      {loading ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : icon}
      {label}
    </button>
  );
}


// Persists the user's last-selected tab across repo switches (module-level, survives unmount)
let lastActiveTab = 'overview';

export function getLastActiveTab(): string {
  return lastActiveTab;
}

export function setLastActiveTab(tab: string): void {
  lastActiveTab = tab;
}

const FALLBACK_TAB = 'overview';
const GOLEM_TAB = 'golem';
const TAB_IDS: ReadonlySet<string> = new Set([FALLBACK_TAB, 'terminal', GOLEM_TAB, 'security', ACHIEVEMENTS_TAB]);

/** Only golem has achievements, and only while their aspect is on. */
function hasAchievementsTab(repo: Pick<Repository, 'hasGolem'>, achievementsEnabled: boolean): boolean {
  return repo.hasGolem && achievementsEnabled;
}

/**
 * Returns the tab if this repo can show it, falling back to overview for an
 * unknown tab id, for golem on a repo without that plugin and for achievements
 * where there is no such tab.
 */
export function resolveAvailableTab(tab: string, repo: Pick<Repository, 'hasGolem'>, achievementsEnabled = false): string {
  if (!TAB_IDS.has(tab)) return FALLBACK_TAB;
  if (tab === GOLEM_TAB && !repo.hasGolem) return FALLBACK_TAB;
  if (tab === ACHIEVEMENTS_TAB && !hasAchievementsTab(repo, achievementsEnabled)) return FALLBACK_TAB;
  return tab;
}

/**
 * Resolves the tab to show for a repo when no explicit tab is requested:
 * the last-used tab, when it is available for this repo.
 */
export function resolveDefaultTab(repo: Pick<Repository, 'hasGolem'>, achievementsEnabled = false): string {
  return resolveAvailableTab(lastActiveTab, repo, achievementsEnabled);
}

// Error boundary to keep a tab crash from taking down repository details.
interface TabErrorBoundaryProps { tabName: string; children: ReactNode }
interface TabErrorBoundaryState { hasError: boolean; error: Error | null }

class TabErrorBoundary extends Component<TabErrorBoundaryProps, TabErrorBoundaryState> {
  state: TabErrorBoundaryState = { hasError: false, error: null };

  static getDerivedStateFromError(error: Error) {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(`[${this.props.tabName}] Render error:`, error, info.componentStack);
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-center">
          <AlertCircle className="w-8 h-8 text-[var(--arc-accent-red)]" />
          <div className="text-[11px] text-[var(--arc-accent-red)] font-medium">
            {this.props.tabName} tab crashed
          </div>
          <div className="text-[10px] text-[var(--arc-text-muted)] max-w-xs">
            {this.state.error?.message || 'An unexpected error occurred'}
          </div>
          <button
            onClick={() => this.setState({ hasError: false, error: null })}
            className="px-3 py-1.5 rounded-sm text-[11px] font-medium bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)] transition-all border border-[var(--arc-bg-hover)]"
          >
            Try Again
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}

export function RepoDetailContent({ repo, activeTab, onTabChange, initialCommand, commandKey, achievementsEnabled = false }: Readonly<RepoDetailContentProps>) {
  const showAchievementsTab = hasAchievementsTab(repo, achievementsEnabled);
  const navItems: SecondaryNavItem[] = [
    { id: 'overview', label: 'Overview', icon: LayoutDashboard, accent: 'var(--arc-accent-cyan)' },
    { id: 'terminal', label: 'Terminal', icon: TerminalIcon, accent: 'var(--arc-accent-blue)' },
    ...(repo.hasGolem ? [{ id: 'golem', label: 'Golem', icon: Rocket, accent: 'var(--arc-accent-cyan)' }] : []),
    { id: 'security', label: 'Security', icon: ShieldCheck, accent: 'var(--arc-accent-red)' },
    ...(showAchievementsTab ? [{ id: ACHIEVEMENTS_TAB, label: ACHIEVEMENTS_TITLE, icon: Award, accent: 'var(--arc-accent-gold)' }] : []),
  ];

  return (
    <Tabs
      value={activeTab}
      onValueChange={onTabChange}
      orientation="vertical"
      className="flex-1 flex flex-row min-h-0"
    >
      <ShellRail items={navItems} aria-label="Repository sections" />
      <div className="flex-1 min-w-0 min-h-0 overflow-hidden flex flex-col">
        <TabsContent value="overview" className="flex-1 overflow-y-auto mt-0">
          <OverviewTab repo={repo} achievementsEnabled={achievementsEnabled} />
        </TabsContent>
        <TabsContent value="terminal" className="flex-1 flex flex-col min-h-0 mt-0" forceMount style={{ display: activeTab === 'terminal' ? undefined : 'none' }}>
          <Suspense fallback={<div className="flex-1 flex items-center justify-center" style={{ color: 'var(--arc-text-secondary)' }}>Loading terminal...</div>}>
            <XTerminal repoPath={repo.path} visible={activeTab === 'terminal'} initialCommand={initialCommand} commandKey={commandKey} />
          </Suspense>
        </TabsContent>
        {repo.hasGolem && (
          <TabsContent value="golem" className="flex-1 flex flex-col min-h-0 mt-0" forceMount style={{ display: activeTab === 'golem' ? undefined : 'none' }}>
            <GolemOpsTab key={repo.id} repo={repo} />
          </TabsContent>
        )}
        <TabsContent value="security" className="flex-1 flex flex-col min-h-0 mt-0" forceMount style={{ display: activeTab === 'security' ? undefined : 'none' }}>
          <TabErrorBoundary tabName="Security">
            <SecurityTab key={repo.id} repo={repo} />
          </TabErrorBoundary>
        </TabsContent>
        {showAchievementsTab && (
          <TabsContent value={ACHIEVEMENTS_TAB} className="flex-1 overflow-y-auto mt-0">
            <TabErrorBoundary tabName={ACHIEVEMENTS_TITLE}>
              <RepoAchievementsTab key={repo.id} repoId={repo.id} />
            </TabErrorBoundary>
          </TabsContent>
        )}
      </div>
    </Tabs>
  );
}
