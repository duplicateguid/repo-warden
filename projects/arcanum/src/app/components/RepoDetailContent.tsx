import { useState, Component, lazy, Suspense, type ErrorInfo, type ReactNode } from 'react';
import { Copy, Check, GitBranch, GitCommit, Clock, Upload, Download, AlertCircle, CheckCircle, Loader2, RotateCcw, LayoutDashboard, Terminal as TerminalIcon, Rocket, ShieldCheck, Tag, Award } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { SecondaryNavItem } from '../shell/SecondaryRail';
import { ShellRail } from '../shell/skinnedNav';
import type { Repository } from './RepoCard';
import { WorktreesSummary } from './familiar/WorktreesSummary';
import type { FamiliarsState } from '../views/useFamiliars';
import { ACHIEVEMENTS_TAB } from '../lib/achievements';
import { GolemStatsPanel } from './GolemStatsPanel';
import { RepoAchievementsTab } from './RepoAchievementsTab';
import { ACHIEVEMENTS_TITLE } from '../skins/golemParts';
import { useSkin } from '../skins/useSkin';
import { RepoLabelEditor } from './RepoLabelEditor';
import { tarotTitle } from './RepoCardTarot';
import { GolemOpsTab } from './GolemOpsTab';
import { SecurityTab } from './security/SecurityTab';
import { ACCENT_FILL, ACCENT_HOVER_FILL, ACTION_INK } from '../lib/controls';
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
  /** Null while the Familiars aspect is off, undefined while that is not known. */
  familiars?: FamiliarsState | null;
  /** Whether an action is running on the repository. */
  busy: boolean;
  /** The workspace's repository action, which reports the outcome and updates the repository. */
  onRepoAction: (repoId: string, action: string) => Promise<void>;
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

type OverviewTabProps = Pick<RepoDetailContentProps, 'repo' | 'achievementsEnabled' | 'familiars' | 'busy' | 'onRepoAction'>;

export function OverviewTab({ repo, achievementsEnabled = false, familiars, busy, onRepoAction }: Readonly<OverviewTabProps>) {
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
            disabled={busy}
            onClick={() => onRepoAction(repo.id, 'pull')}
            className="bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]"
          />
          <QuickActionButton
            label="Sync"
            icon={<RotateCcw className="w-3.5 h-3.5" />}
            disabled={busy}
            onClick={() => onRepoAction(repo.id, 'sync')}
            className={`${ACCENT_FILL.cyan} ${ACCENT_HOVER_FILL.cyan} ${ACTION_INK}`}
          />
        </div>
      </div>

      <WorktreesSummary repoId={repo.id} initial={repo.worktrees} familiars={familiars} />

      {repo.hasGolem && <GolemStatsPanel key={repo.id} repoId={repo.id} showAchievements={achievementsEnabled} />}
    </div>
  );
}

function QuickActionButton({ label, icon, onClick, className, disabled }: Readonly<{ label: string; icon: React.ReactNode; onClick: () => Promise<void>; className: string; disabled: boolean }>) {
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
      disabled={loading || disabled}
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

export function RepoDetailContent({ repo, activeTab, onTabChange, initialCommand, commandKey, achievementsEnabled = false, familiars, busy, onRepoAction }: Readonly<RepoDetailContentProps>) {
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
          <OverviewTab repo={repo} achievementsEnabled={achievementsEnabled} familiars={familiars} busy={busy} onRepoAction={onRepoAction} />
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
