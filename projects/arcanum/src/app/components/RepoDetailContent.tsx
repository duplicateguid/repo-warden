import { useState, useEffect, useRef, useCallback, Component, lazy, Suspense, type ErrorInfo, type ReactNode } from 'react';
import { Copy, Check, GitBranch, GitCommit, Clock, Upload, Download, AlertCircle, CheckCircle, Loader2, RotateCcw, GitMerge, Trash2, Lock, Eraser, LayoutDashboard, Terminal as TerminalIcon, Rocket, ShieldCheck, Globe, Tag } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import { SecondaryRail, type SecondaryNavItem } from '../shell/SecondaryRail';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import type { Repository, WorktreeInfo } from './RepoCard';
import { api, type PRDisplayFields } from '../api/client';
import { PRBadge } from './PRBadge';
import { Checkbox } from './Checkbox';
import { toast } from 'sonner';
import { GolemStatsPanel } from './GolemStatsPanel';
import { useAppearance } from '../context/AppearanceContext';
import { RepoLabelEditor } from './RepoLabelEditor';
import { tarotTitle } from './RepoCardTarot';
import { GolemOpsTab } from './GolemOpsTab';
import { SecurityTab } from './security/SecurityTab';
import { ACCENT_FILL, ACCENT_HOVER_FILL, ACTION_INK, accentAction } from '../lib/controls';

const XTerminal = lazy(() => import('./XTerminal'));


interface RepoDetailContentProps {
  repo: Repository;
  activeTab: string;
  onTabChange: (tab: string) => void;
  initialCommand?: string;
  commandKey?: number;
  prDisplayFields?: PRDisplayFields;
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

function RemoteProtocolIcon({ protocol }: Readonly<{ protocol: Repository['remoteProtocol'] }>) {
  if (protocol === 'ssh') {
    return <Lock className="w-3.5 h-3.5 text-[var(--arc-accent-green)]" />;
  }
  if (protocol === 'https') {
    return <Globe className="w-3.5 h-3.5 text-[var(--arc-accent-gold)]" />;
  }
  return <Globe className="w-3.5 h-3.5 text-[var(--arc-text-muted)]" />;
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

export function OverviewTab({ repo, prDisplayFields }: Readonly<{ repo: Repository; prDisplayFields?: PRDisplayFields }>) {
  const { appearance } = useAppearance();
  return (
    <div className="space-y-4 p-4">
      {appearance.cardStyle === 'tarot' && (
        <RepoLabelEditor repoId={repo.id} repoName={repo.name} stateTitle={tarotTitle(repo.status, false, false)} />
      )}

      {/* Path */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Path</span>
        <div className="flex items-center gap-2 mt-0.5">
          <span className="text-xs text-[var(--arc-text-secondary)] truncate flex-1 font-mono">{repo.path}</span>
          <CopyButton text={repo.path} />
        </div>
      </div>

      {/* Branch */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Branch</span>
        <div className="flex items-center gap-2 mt-0.5">
          <GitBranch className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
          <span className="text-sm text-[var(--arc-text-primary)]">{repo.branch}</span>
        </div>
      </div>

      {/* Status */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Status</span>
        <div className="flex items-center gap-2 mt-0.5">
          {(() => {
            const Icon = statusIcons[repo.status] || AlertCircle;
            const color = statusColors[repo.status] || 'text-[var(--arc-text-muted)]';
            return (
              <>
                <Icon className={`w-3.5 h-3.5 ${color}`} />
                <span className={`text-sm capitalize ${color}`}>{repo.status}</span>
              </>
            );
          })()}
        </div>
      </div>

      {/* Version */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Version</span>
        <div className="flex items-center gap-2 mt-0.5">
          <Tag className="w-3.5 h-3.5 text-[var(--arc-accent-purple)]" />
          {repo.version ? (
            <span className="text-sm text-[var(--arc-text-primary)] font-mono">v{repo.version}</span>
          ) : (
            <span className="text-sm text-[var(--arc-text-muted)] font-mono">—</span>
          )}
        </div>
      </div>

      {/* Remote */}
      <div>
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">Remote</span>
        <div className="flex items-center gap-2 mt-0.5">
          <RemoteProtocolIcon protocol={repo.remoteProtocol} />
          <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium">{repo.remoteProtocol}</span>
          {repo.remoteUrl ? (
            <>
              <span className="text-xs text-[var(--arc-text-secondary)] truncate flex-1 font-mono" title={repo.remoteUrl}>{repo.remoteUrl}</span>
              <CopyButton text={repo.remoteUrl} />
            </>
          ) : (
            <span className="text-xs text-[var(--arc-text-muted)] truncate flex-1 font-mono">—</span>
          )}
        </div>
      </div>

      {/* Stats */}
      <div className="grid grid-cols-2 gap-3">
        <div className="bg-[var(--arc-bg-alt)] rounded-sm p-2">
          <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)]">Last Commit</span>
          <div className="flex items-center gap-1.5 mt-0.5">
            <GitCommit className="w-3.5 h-3.5 text-[var(--arc-accent-blue)]" />
            <span className="text-xs text-[var(--arc-text-secondary)]">{repo.lastCommit}</span>
          </div>
        </div>
        <div className="bg-[var(--arc-bg-alt)] rounded-sm p-2">
          <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)]">Last Pull</span>
          <div className="flex items-center gap-1.5 mt-0.5">
            <Clock className="w-3.5 h-3.5 text-[var(--arc-accent-blue)]" />
            <span className="text-xs text-[var(--arc-text-secondary)]">{repo.lastPull}</span>
          </div>
        </div>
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

      <WorktreesSection
        repoId={repo.id}
        initial={repo.worktrees}
        isGitHub={repo.isGitHub}
        prDisplayFields={prDisplayFields}
      />

      {repo.hasGolem && <GolemStatsPanel key={repo.id} repoId={repo.id} />}
    </div>
  );
}

type StatusMeta = { label: string; color: string; Icon: React.ComponentType<{ className?: string }> };

const wtStatusMeta: Record<string, StatusMeta> = {
  clean: { label: 'Clean', color: '--arc-accent-green', Icon: CheckCircle },
  uncommitted: { label: 'Uncommitted', color: '--arc-accent-gold', Icon: AlertCircle },
  ahead: { label: 'Ahead', color: '--arc-accent-cyan', Icon: Upload },
  behind: { label: 'Behind', color: '--arc-accent-blue', Icon: Download },
  diverged: { label: 'Diverged', color: '--arc-accent-purple', Icon: RotateCcw },
  conflict: { label: 'Conflict', color: '--arc-accent-red', Icon: AlertCircle },
};

function worktreeLabel(wt: WorktreeInfo): string {
  if (wt.branch) return wt.branch;
  if (wt.detached) return `detached @ ${wt.head}`;
  return wt.head || '(unknown)';
}

// A clean, merged worktree (or one whose folder is gone) is stale and will be
// removed by Prune. Dirty merged worktrees are kept — work may have continued.
function isStaleWorktree(wt: WorktreeInfo): boolean {
  if (wt.isMain) return false;
  if (wt.prunable) return true;
  const dirty = wt.uncommittedChanges > 0 || wt.status === 'conflict';
  return wt.merged && !wt.locked && !dirty;
}

export function getWorktreeBorderClass(wt: WorktreeInfo): string {
  if (isStaleWorktree(wt)) return 'border-[var(--arc-accent-orange)]/40';
  if (wt.isMain) return 'border-[var(--arc-accent-cyan)]/40';
  return 'border-[var(--arc-border)]';
}

function Pill({ icon, label, color }: Readonly<{ icon: React.ReactNode; label: string; color: string }>) {
  return (
    <span
      className="inline-flex items-center gap-1 text-[10px] px-1.5 py-0.5 rounded-full border whitespace-nowrap"
      style={{ color: `var(${color})`, borderColor: `color-mix(in srgb, var(${color}) 40%, transparent)` }}
    >
      {icon}
      {label}
    </span>
  );
}

function WorktreeBadges({ wt }: Readonly<{ wt: WorktreeInfo }>) {
  const meta = wt.status ? wtStatusMeta[wt.status] : undefined;
  const uncommittedSuffix = wt.uncommittedChanges > 0 ? ` (${wt.uncommittedChanges})` : '';
  return (
    <div className="flex items-center gap-1.5 shrink-0">
      {wt.prunable && <Pill icon={<AlertCircle className="w-3 h-3" />} label="Missing" color="--arc-accent-red" />}
      {wt.merged && (
        <Pill
          icon={<GitMerge className="w-3 h-3" />}
          label="Merged"
          color={isStaleWorktree(wt) ? '--arc-accent-orange' : '--arc-accent-purple'}
        />
      )}
      {wt.locked && <Pill icon={<Lock className="w-3 h-3" />} label="Locked" color="--arc-accent-gold" />}
      {meta && (
        <Pill
          icon={<meta.Icon className="w-3 h-3" />}
          label={`${meta.label}${uncommittedSuffix}`}
          color={meta.color}
        />
      )}
    </div>
  );
}

function WorktreeRow({
  wt,
  pending,
  selected,
  onToggleSelected,
  onRemove,
  repoId,
  isGitHub,
  prDisplayFields,
}: Readonly<{
  wt: WorktreeInfo;
  pending: boolean;
  selected: boolean;
  onToggleSelected: (path: string) => void;
  onRemove: (wt: WorktreeInfo) => void;
  repoId: string;
  isGitHub: boolean;
  prDisplayFields?: PRDisplayFields;
}>) {
  const [copied, setCopied] = useState(false);
  const copyResetTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => () => {
    if (copyResetTimer.current) {
      clearTimeout(copyResetTimer.current);
    }
  }, []);
  const copyPath = () => {
    navigator.clipboard.writeText(wt.path);
    setCopied(true);
    if (copyResetTimer.current) {
      clearTimeout(copyResetTimer.current);
    }
    copyResetTimer.current = setTimeout(() => setCopied(false), 1500);
  };

  const borderClass = getWorktreeBorderClass(wt);

  return (
    <div className={`rounded-md border p-2.5 ${borderClass} ${wt.prunable ? 'opacity-70' : ''}`}>
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0">
          {!wt.isMain && (
            <Checkbox
              checked={selected}
              onChange={() => onToggleSelected(wt.path)}
              disabled={pending}
              aria-label={`Select worktree ${worktreeLabel(wt)}`}
            />
          )}
          <GitBranch className="w-3.5 h-3.5 text-[var(--arc-accent-purple)] shrink-0" />
          <span className="text-sm text-[var(--arc-text-primary)] truncate">{worktreeLabel(wt)}</span>
          {wt.isMain && <span className="text-[9px] px-1.5 py-0.5 rounded-full border border-[var(--arc-accent-cyan)]/40 text-[var(--arc-accent-cyan)]">main</span>}
        </div>
        <WorktreeBadges wt={wt} />
      </div>
      {isGitHub && wt.branch && !wt.prunable && (
        <div className="mt-1.5 pl-5">
          <PRBadge
            repoId={repoId}
            isGitHub={isGitHub}
            branch={wt.branch}
            displayFields={prDisplayFields}
            hideWhenEmpty
          />
        </div>
      )}
      <div className="flex items-center gap-2 mt-1.5 pl-5">
        {wt.head && <span className="text-[10px] font-mono text-[var(--arc-text-secondary)]">{wt.head}</span>}
        <span className="text-[10px] font-mono text-[var(--arc-text-muted)] truncate flex-1">{wt.path}</span>
        <button onClick={copyPath} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)]" title="Copy path">
          {copied ? <Check className="w-3 h-3 text-[var(--arc-accent-green)]" /> : <Copy className="w-3 h-3" />}
        </button>
        {!wt.isMain && (
          <button
            onClick={() => onRemove(wt)}
            disabled={pending}
            className="text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/15 rounded-sm p-0.5 disabled:opacity-50"
            title="Remove worktree"
          >
            {pending ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Trash2 className="w-3.5 h-3.5" />}
          </button>
        )}
      </div>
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
  worktrees: WorktreeInfo[] | null;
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

function WorktreesSection({
  repoId,
  initial,
  isGitHub,
  prDisplayFields,
}: Readonly<{
  repoId: string;
  initial?: WorktreeInfo[];
  isGitHub: boolean;
  prDisplayFields?: PRDisplayFields;
}>) {
  const [worktrees, setWorktrees] = useState<WorktreeInfo[]>(initial ?? []);
  const [loading, setLoading] = useState(true);
  const [pendingPath, setPendingPath] = useState<string | null>(null);
  const [pruning, setPruning] = useState(false);
  const [selectedPaths, setSelectedPaths] = useState<ReadonlySet<string>>(new Set());
  const [bulkRemoving, setBulkRemoving] = useState(false);
  const [confirmDialog, confirm] = useConfirmDialog();

  const toggleSelected = useCallback((path: string) => {
    setSelectedPaths((prev) => {
      const next = new Set(prev);
      if (!next.delete(path)) next.add(path);
      return next;
    });
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { worktrees: wts } = await api.listWorktrees(repoId);
      setWorktrees(wts);
    } catch (e) {
      toast.error(`Failed to load worktrees: ${(e as Error).message}`);
    } finally {
      setLoading(false);
    }
  }, [repoId]);

  useEffect(() => { void load(); }, [load]);

  const removeWorktree = async (wt: WorktreeInfo) => {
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
        'Removes worktrees whose branches are already merged into the default branch (clean ones only) and any entries whose folders are gone. Dirty or unmerged worktrees are left untouched.',
      confirmLabel: 'Prune',
    });
    if (!confirmed) return;
    setPruning(true);
    try {
      const { worktrees: wts } = await api.pruneWorktrees(repoId);
      setWorktrees(wts);
      toast.success('Pruned stale worktrees');
    } catch (e) {
      toast.error(`Prune failed: ${(e as Error).message}`);
    } finally {
      setPruning(false);
    }
  };

  // The main checkout is the repo itself, not a linked worktree — exclude it.
  const linked = worktrees.filter((w) => !w.isMain);
  // Selection is by path and outlives list refreshes, so only count what is
  // still there.
  const selected = linked.filter((w) => selectedPaths.has(w.path));
  const allSelected = linked.length > 0 && selected.length === linked.length;

  const toggleSelectAll = () => {
    setSelectedPaths(allSelected ? new Set() : new Set(linked.map((w) => w.path)));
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

  if (!loading && linked.length === 0) return null;

  const staleCount = linked.filter(isStaleWorktree).length;

  return (
    <div className="border-t border-[var(--arc-border)] pt-4 mt-2">
      {confirmDialog}
      <div className="flex items-center justify-between mb-2">
        <span className="text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium flex items-center gap-1.5">
          <GitMerge className="w-3 h-3" /> Worktrees{linked.length > 0 ? ` · ${linked.length}` : ''}
        </span>
        <button
          onClick={prune}
          disabled={pruning || bulkRemoving}
          className={accentAction('orange', 'sm')}
          title="Remove merged, clean worktrees and entries whose folders are gone"
        >
          {pruning ? <Loader2 className="w-3 h-3 animate-spin" /> : <Eraser className="w-3 h-3" />}
          Prune stale{staleCount > 0 ? ` (${staleCount})` : ''}
        </button>
      </div>
      {!loading && (
        <div className="flex items-center justify-between gap-2 mb-2 min-h-6">
          <label className="flex items-center gap-1.5 text-[11px] text-[var(--arc-text-secondary)] cursor-pointer">
            <Checkbox
              checked={allSelected}
              onChange={toggleSelectAll}
              disabled={bulkRemoving}
              aria-label="Select all worktrees"
            />
            {selected.length > 0 ? `${selected.length} selected` : 'Select all'}
          </label>
          {selected.length > 0 && (
            <div className="flex items-center gap-1.5">
              <button
                onClick={() => removeSelected(false)}
                disabled={bulkRemoving}
                className={accentAction('orange', 'sm')}
                title="Remove the selected worktrees, skipping any with uncommitted changes or a lock"
              >
                {bulkRemoving ? <Loader2 className="w-3 h-3 animate-spin" /> : <Trash2 className="w-3 h-3" />}
                Remove ({selected.length})
              </button>
              <button
                onClick={() => removeSelected(true)}
                disabled={bulkRemoving}
                className={accentAction('red', 'sm')}
                title="Force-remove the selected worktrees, discarding uncommitted changes and ignoring locks"
              >
                <Trash2 className="w-3 h-3" />
                Force remove ({selected.length})
              </button>
            </div>
          )}
        </div>
      )}
      {loading ? (
        <div className="flex items-center gap-2 text-xs text-[var(--arc-text-muted)] py-2">
          <Loader2 className="w-3.5 h-3.5 animate-spin" /> Loading worktrees…
        </div>
      ) : (
        <div className="space-y-2">
          {linked.map((wt) => (
            <WorktreeRow
              key={wt.path}
              wt={wt}
              pending={pendingPath === wt.path || (bulkRemoving && selectedPaths.has(wt.path))}
              selected={selectedPaths.has(wt.path)}
              onToggleSelected={toggleSelected}
              onRemove={removeWorktree}
              repoId={repoId}
              isGitHub={isGitHub}
              prDisplayFields={prDisplayFields}
            />
          ))}
        </div>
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
const TAB_IDS: ReadonlySet<string> = new Set([FALLBACK_TAB, 'terminal', GOLEM_TAB, 'security']);

/**
 * Returns the tab if this repo can show it, falling back to overview for an
 * unknown tab id and for golem on a repo without that plugin.
 */
export function resolveAvailableTab(tab: string, repo: Pick<Repository, 'hasGolem'>): string {
  if (!TAB_IDS.has(tab)) return FALLBACK_TAB;
  if (tab === GOLEM_TAB && !repo.hasGolem) return FALLBACK_TAB;
  return tab;
}

/**
 * Resolves the tab to show for a repo when no explicit tab is requested:
 * the last-used tab, when it is available for this repo.
 */
export function resolveDefaultTab(repo: Pick<Repository, 'hasGolem'>): string {
  return resolveAvailableTab(lastActiveTab, repo);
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

export function RepoDetailContent({ repo, activeTab, onTabChange, initialCommand, commandKey, prDisplayFields }: Readonly<RepoDetailContentProps>) {
  const navItems: SecondaryNavItem[] = [
    { id: 'overview', label: 'Overview', icon: LayoutDashboard, accent: 'var(--arc-accent-cyan)' },
    { id: 'terminal', label: 'Terminal', icon: TerminalIcon, accent: 'var(--arc-accent-blue)' },
    ...(repo.hasGolem ? [{ id: 'golem', label: 'Golem', icon: Rocket, accent: 'var(--arc-accent-cyan)' }] : []),
    { id: 'security', label: 'Security', icon: ShieldCheck, accent: 'var(--arc-accent-red)' },
  ];

  return (
    <Tabs
      value={activeTab}
      onValueChange={onTabChange}
      orientation="vertical"
      className="flex-1 flex flex-row min-h-0"
    >
      <SecondaryRail items={navItems} aria-label="Repository sections" />
      <div className="flex-1 min-w-0 min-h-0 overflow-hidden flex flex-col">
        <TabsContent value="overview" className="flex-1 overflow-y-auto mt-0">
          <OverviewTab repo={repo} prDisplayFields={prDisplayFields} />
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
      </div>
    </Tabs>
  );
}
