import { GitBranch, GitCommit, GitPullRequest, Terminal, Upload, Download, AlertCircle, CheckCircle, Clock, GripVertical, Loader2, Pin, PinOff, GitMerge, RotateCcw, AlertTriangle, Globe, Tag, Snowflake } from 'lucide-react';
import { SecurityShieldBadge } from './security/SecurityShieldBadge';
import { memo, useRef } from 'react';
import { useDrag, useDrop, type ConnectDragSource } from 'react-dnd';
import { PRBadge } from './PRBadge';
import { CantripMenu } from './CantripMenu';
import { CardDocsControls } from './DocsControls';
import { useAppearance } from '../context/AppearanceContext';
import type { PRDisplayFields, PRInfo, Repository as ApiRepository } from '../api/client';
import { StateGlyph } from './familiar/StateGlyph';
import { STATE_META } from './familiar/stateMeta';

export type RepoStatus = 'clean' | 'uncommitted' | 'ahead' | 'behind' | 'diverged' | 'conflict';

export interface WorktreeInfo {
  path: string;
  branch: string;
  head: string;
  isMain: boolean;
  isBare: boolean;
  detached: boolean;
  locked: boolean;
  lockReason?: string;
  prunable: boolean;
  prunableReason?: string;
  merged: boolean;
  status: RepoStatus | '';
  uncommittedChanges: number;
}

export interface Repository extends Pick<ApiRepository, 'worktreeState' | 'worktreeCount'> {
  id: string;
  name: string;
  path: string;
  branch: string;
  status: RepoStatus;
  lastCommit: string;
  lastPull: string;
  ahead: number;
  behind: number;
  uncommittedChanges: number;
  isGitHub: boolean;
  hasGolem: boolean;
  hasDocs?: boolean;
  ecosystems?: string[];
  ecosystemPaths?: Record<string, string[]>;
  headCommit?: string;
  securitySummary?: { critical: number; high: number; medium: number; low: number; negligible: number; total: number } | null;
  securityStatus?: string;
  remoteUrl: string;
  remoteProtocol: 'ssh' | 'https' | 'unknown';
  isWorktree?: boolean;
  mainRepoPath?: string;
  worktrees?: WorktreeInfo[];
  version?: string;
}

/** Total linked worktrees beyond the main one, and whether any are dirty. */
export function worktreeSummary(repo: Pick<Repository, 'worktrees'>): { count: number; dirty: number } {
  const linked = (repo.worktrees ?? []).filter((w) => !w.isMain);
  if (linked.length === 0) return { count: 0, dirty: 0 };
  const dirty = linked.filter((w) => w.uncommittedChanges > 0 || w.status === 'conflict').length;
  return { count: linked.length, dirty };
}

export interface RepoCardProps {
  repo: Repository;
  index: number;
  onAction: (repoId: string, action: string) => void;
  moveRepo: (dragIndex: number, hoverIndex: number) => void;
  onDrop?: () => void;
  isLoading?: boolean;
  isPinned?: boolean;
  isFrozen?: boolean;
  isDndEnabled?: boolean;
  syncError?: string;
  prDisplayFields?: PRDisplayFields;
  onPRLoaded?: (repoId: string, pr: PRInfo | null) => void;
  /** 1-based position in its grid. Only the Tarot style draws it. */
  ordinal?: number;
}

export const statusConfig: Record<string, { label: string; icon: typeof CheckCircle; color: string; bgColor: string; borderColor: string }> = {
  clean: {
    label: 'Clean',
    icon: CheckCircle,
    color: 'text-[var(--arc-accent-green)]',
    bgColor: 'bg-[var(--arc-accent-green)]/15',
    borderColor: 'border-[var(--arc-accent-green)]/50'
  },
  uncommitted: {
    label: 'Uncommitted',
    icon: AlertCircle,
    color: 'text-[var(--arc-accent-gold)]',
    bgColor: 'bg-[var(--arc-accent-gold)]/15',
    borderColor: 'border-[var(--arc-accent-gold)]/50'
  },
  ahead: {
    label: 'Ahead of Remote',
    icon: Upload,
    color: 'text-[var(--arc-accent-cyan)]',
    bgColor: 'bg-[var(--arc-accent-cyan)]/15',
    borderColor: 'border-[var(--arc-accent-cyan)]/50'
  },
  behind: {
    label: 'Behind Remote',
    icon: Download,
    color: 'text-[var(--arc-accent-blue)]',
    bgColor: 'bg-[var(--arc-accent-blue)]/15',
    borderColor: 'border-[var(--arc-accent-blue)]/50'
  },
  diverged: {
    label: 'Diverged',
    icon: GitPullRequest,
    color: 'text-[var(--arc-accent-purple)]',
    bgColor: 'bg-[var(--arc-accent-purple)]/15',
    borderColor: 'border-[var(--arc-accent-purple)]/50'
  },
  conflict: {
    label: 'Conflict',
    icon: AlertCircle,
    color: 'text-[var(--arc-accent-red)]',
    bgColor: 'bg-[var(--arc-accent-red)]/15',
    borderColor: 'border-[var(--arc-accent-red)]/50'
  }
};

export const defaultStatus = {
  label: 'Unknown',
  icon: AlertCircle,
  color: 'text-[var(--arc-text-secondary)]',
  bgColor: 'bg-[var(--arc-text-muted)]/15',
  borderColor: 'border-[var(--arc-text-muted)]/50'
};

/**
 * Shared geometry for the compact metadata pills in row 3 and for the worktree /
 * protocol badges. Keeping one string means a pill added later cannot drift into
 * its own padding, radius, or icon size.
 */
export /** Chip text size. The Tarot paper face raises it through --arc-chip-size (skins/tarot.css). */
const CHIP_TEXT = 'text-[length:var(--arc-chip-size,11px)]';
const CHIP_BASE = 'inline-flex items-center gap-1 px-2 py-1 rounded-sm leading-tight whitespace-nowrap';
/** Icon size used inside every chip. */
export const CHIP_ICON = 'w-3 h-3 shrink-0';

function isProtectedBranch(branch: string): boolean {
  const lower = branch.toLowerCase();
  return lower === 'main' || lower === 'master' || lower.startsWith('release/');
}

function cardBorderColor(statusBorder: string, isPinned: boolean): string {
  if (isPinned) return 'border-[var(--arc-accent-gold)]/60';
  return statusBorder;
}

function cardRing(isPinned: boolean): string {
  if (isPinned) return 'ring-1 ring-[var(--arc-accent-gold)]/30';
  return '';
}

export const FROZEN_LABEL_OFF = 'Freeze (exclude from auto-sync)';
export const FROZEN_LABEL_ON = 'Frozen — click to resume auto-sync';
const FROZEN_HATCH = 'bg-[repeating-linear-gradient(135deg,transparent_0_6px,color-mix(in_srgb,var(--arc-accent-cyan)_6%,transparent)_6px_7px)]';
const FROZEN_BORDER = 'border-dashed border-[var(--arc-accent-cyan)]/60';
const FROZEN_RAIL = 'shadow-[inset_3px_0_0_var(--arc-accent-cyan)]';

function frozenClasses(isFrozen: boolean, isPinned: boolean): string {
  if (!isFrozen) return '';
  return isPinned ? `${FROZEN_RAIL} ${FROZEN_HATCH}` : `${FROZEN_BORDER} ${FROZEN_HATCH}`;
}

function cardClassName(statusBorder: string, isPinned: boolean, isOver: boolean, isFrozen = false): string {
  const overRing = isOver
    ? 'ring-2 ring-[var(--arc-accent-cyan)] shadow-2xl shadow-[var(--arc-accent-cyan)]/40'
    : 'hover:border-[var(--arc-accent-cyan)]/60 hover:bg-[var(--arc-bg-hover)]/40';
  // Flat surface, not a gradient: the card is a data container read at a glance,
  // and a two-stop fill behind small type only makes the contrast vary down the
  // card. Depth comes from the border and the hover tint instead.
  return `group relative rounded-md border cursor-pointer ${cardBorderColor(statusBorder, isPinned)} bg-[var(--arc-bg-surface)] p-[var(--arc-density-card-pad)] transition-[background-color,border-color,box-shadow] duration-[var(--arc-duration-base)] ease-[var(--arc-ease-out)] ${overRing} ${cardRing(isPinned)} ${frozenClasses(isFrozen, isPinned)}`;
}

export function FreezeButton({ isFrozen, onFreeze }: Readonly<{ isFrozen: boolean; onFreeze: () => void }>) {
  const label = isFrozen ? FROZEN_LABEL_ON : FROZEN_LABEL_OFF;
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={(e) => { e.stopPropagation(); onFreeze(); }}
      className={`relative z-10 shrink-0 transition-[color,opacity] duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ${isFrozen ? 'text-[var(--arc-accent-cyan)] hover:text-[var(--arc-accent-cyan)]/70' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] opacity-0 group-hover:opacity-100 focus-visible:opacity-100'}`}
    >
      <Snowflake className="w-4 h-4" />
    </button>
  );
}

export function RepoCardHandle({ isDndEnabled, isPinned, dragRef, onPin }: Readonly<{ isDndEnabled?: boolean; isPinned?: boolean; dragRef: ConnectDragSource; onPin: () => void }>) {
  if (isDndEnabled) {
    return (
      <button
        // react-dnd's connector returns ReactElement | null. React 19 treats a
        // ref callback's return value as a cleanup function, so the connector
        // cannot be passed directly — wrap it to return void.
        ref={(node) => { dragRef(node); }}
        type="button"
        aria-label="Drag to reorder"
        className="relative z-10 cursor-grab active:cursor-grabbing text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors shrink-0"
        title="Drag to reorder"
      >
        <GripVertical className="w-4 h-4" />
      </button>
    );
  }
  return (
    <button
      type="button"
      aria-label={isPinned ? 'Unpin' : 'Pin to top'}
      onClick={(e) => { e.stopPropagation(); onPin(); }}
      className={`relative z-10 shrink-0 transition-[color,opacity] duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ${isPinned ? 'text-[var(--arc-accent-gold)] hover:text-[var(--arc-accent-gold)]/70' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-gold)] opacity-0 group-hover:opacity-100 focus-visible:opacity-100'}`}
      title={isPinned ? 'Unpin' : 'Pin to top'}
    >
      {isPinned ? <Pin className="w-4 h-4" /> : <PinOff className="w-4 h-4" />}
    </button>
  );
}

/** `3 linked worktrees`. */
const linkedWorktrees = (count: number) => `${count} linked ${count === 1 ? 'worktree' : 'worktrees'}`;

/**
 * The worktree chip: the glyph of the most urgent state among the repo's
 * worktrees, and how many there are. The glyph carries the state's name and the
 * tooltip spells it out, so the state is never told by colour alone.
 */
export function WorktreeBadge({ repo }: Readonly<{ repo: Repository }>) {
  // Only the repo list sends the count and state; a single-repo response has the worktrees.
  const count = repo.worktreeCount ?? worktreeSummary(repo).count;
  if (count === 0) return null;
  const state = repo.worktreeState;
  const title = state ? `${linkedWorktrees(count)}; most urgent: ${STATE_META[state].label}` : linkedWorktrees(count);
  return (
    <div
      title={title}
      className={`${CHIP_BASE} ${CHIP_TEXT} border border-[var(--arc-border)] bg-[var(--arc-bg-alt)] text-[var(--arc-text-secondary)]`}
    >
      {state ? <StateGlyph state={state} /> : <GitMerge className={CHIP_ICON} />}
      <span className="tabular-nums">{count}</span>
    </div>
  );
}

/**
 * Shared geometry + motion for the row-4 action buttons. Every action is the
 * same size and the same shape; only the tint distinguishes destructive-ish
 * git operations from neutral ones.
 */
const ACTION_COMMON = 'flex items-center justify-center transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] disabled:opacity-50 disabled:cursor-not-allowed';
const BOXED_BASE = `${ACTION_COMMON} px-2 py-1.5 rounded-sm text-xs`;
const BOXED_NEUTRAL = `${BOXED_BASE} bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]`;
const BOXED_ICON = 'w-3.5 h-3.5';
const BARE_BASE = `${ACTION_COMMON} h-6 w-6 shrink-0 rounded-sm hover:bg-[var(--arc-border)]/50`;
const BARE_ICON = 'w-4 h-4';

/** `boxed` is the Ledger card's filled buttons; `bare` is the Tarot card's coloured icons. */
export type RepoActionVariant = 'boxed' | 'bare';

const PULL_LABEL = 'Git pull';
const AMEND_LABEL = 'Amend last commit & force push';
const SYNC_LABEL = 'Sync: fetch, rebase & push';
const TERMINAL_LABEL = 'Open in terminal';

function ActionButton({ label, className, disabled, onClick, children }: Readonly<{ label: string; className: string; disabled?: boolean; onClick: () => void; children: React.ReactNode }>) {
  return (
    <button type="button" aria-label={label} title={label} onClick={onClick} disabled={disabled} className={className}>
      {children}
    </button>
  );
}

export function RepoActions({ repo, isLoading, onAction, variant = 'boxed' }: Readonly<{ repo: Repository; isLoading?: boolean; onAction: (repoId: string, action: string) => void; variant?: RepoActionVariant }>) {
  const bare = variant === 'bare';
  const icon = bare ? BARE_ICON : BOXED_ICON;
  const canAmend = (repo.uncommittedChanges > 0 || repo.ahead > 0) && !isProtectedBranch(repo.branch);
  return (
    <>
      {repo.status !== 'clean' && (
        <ActionButton label={PULL_LABEL} className={bare ? `${BARE_BASE} text-[var(--arc-text-primary)]` : BOXED_NEUTRAL} disabled={isLoading} onClick={() => onAction(repo.id, 'pull')}>
          {isLoading ? <Loader2 className={`${icon} animate-spin`} /> : <Download className={icon} />}
        </ActionButton>
      )}
      {canAmend && (
        <button
          type="button"
          aria-label={AMEND_LABEL}
          title={AMEND_LABEL}
          onClick={() => onAction(repo.id, 'amend')}
          disabled={isLoading}
          className={bare ? `${BARE_BASE} text-[var(--arc-accent-orange)]` : `${BOXED_BASE} bg-[var(--arc-accent-gold)]/15 text-[var(--arc-accent-gold)] hover:bg-[var(--arc-accent-gold)]/25`}
        >
          <GitMerge className={icon} />
        </button>
      )}
      <button
        type="button"
        aria-label={SYNC_LABEL}
        title={SYNC_LABEL}
        onClick={() => onAction(repo.id, 'sync')}
        disabled={isLoading}
        className={bare ? `${BARE_BASE} text-[var(--arc-accent-green)]` : `${BOXED_BASE} bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25`}
      >
        <RotateCcw className={icon} />
      </button>
      <ActionButton label={TERMINAL_LABEL} className={bare ? `${BARE_BASE} text-[var(--arc-accent-purple)]` : BOXED_NEUTRAL} onClick={() => onAction(repo.id, 'terminal')}>
        <Terminal className={icon} />
      </ActionButton>
    </>
  );
}

/** HTTPS remote chip; clicking it switches the remote to SSH. */
export function HttpsBadge({ repo, isLoading, onAction }: Readonly<{ repo: Repository; isLoading?: boolean; onAction: (repoId: string, action: string) => void }>) {
  if (repo.remoteProtocol !== 'https') return null;
  return (
    <button
      onClick={(e) => { e.stopPropagation(); onAction(repo.id, 'switch-to-ssh'); }}
      disabled={isLoading}
      className={`${CHIP_BASE} relative z-10 ${CHIP_TEXT} border bg-[var(--arc-accent-gold)]/10 text-[var(--arc-accent-gold)] border-[var(--arc-accent-gold)]/30 hover:bg-[var(--arc-accent-gold)]/20 transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] disabled:opacity-50`}
      title="Click to switch to SSH"
    >
      <Globe className={CHIP_ICON} />
      <span>HTTPS</span>
    </button>
  );
}

export function SyncErrorNote({ syncError }: Readonly<{ syncError?: string }>) {
  if (!syncError) return null;
  return (
    <div className="flex items-center gap-1 text-[var(--arc-accent-red)]" title={syncError}>
      <AlertTriangle className="w-3 h-3" />
      <span className={CHIP_TEXT}>sync failed</span>
    </div>
  );
}

/** Resolved repo version chip, shown only when the appearance setting allows it. */
export function VersionChip({ repo }: Readonly<{ repo: Repository }>) {
  const { appearance } = useAppearance();
  if (!appearance.showVersion || !repo.version) return null;
  return (
    <div className={`${CHIP_BASE} text-[var(--arc-accent-purple)] bg-[var(--arc-accent-purple)]/10 border border-[var(--arc-accent-purple)]/30`} title={`Version ${repo.version}`}>
      <Tag className={CHIP_ICON} />
      <span>v{repo.version}</span>
    </div>
  );
}

/** Ahead / behind / uncommitted counts and the security shield. */
export function RepoCountChips({ repo, onAction }: Readonly<{ repo: Repository; onAction: (repoId: string, action: string) => void }>) {
  return (
    <>
      {repo.ahead > 0 && (
        <div className={`${CHIP_BASE} text-[var(--arc-accent-cyan)] bg-[var(--arc-accent-cyan)]/10 border border-[var(--arc-accent-cyan)]/30`} title={`${repo.ahead} commits ahead of remote`}>
          <Upload className={CHIP_ICON} />
          <span>{repo.ahead}↑</span>
        </div>
      )}
      {repo.behind > 0 && (
        <div className={`${CHIP_BASE} text-[var(--arc-accent-blue)] bg-[var(--arc-accent-blue)]/10 border border-[var(--arc-accent-blue)]/30`} title={`${repo.behind} commits behind remote`}>
          <Download className={CHIP_ICON} />
          <span>{repo.behind}↓</span>
        </div>
      )}
      {repo.uncommittedChanges > 0 && (
        <div className={`${CHIP_BASE} text-[var(--arc-accent-gold)] bg-[var(--arc-accent-gold)]/10 border border-[var(--arc-accent-gold)]/30`} title={`${repo.uncommittedChanges} uncommitted changes`}>
          <AlertCircle className={CHIP_ICON} />
          <span>{repo.uncommittedChanges} Δ</span>
        </div>
      )}
      {(repo.securitySummary || repo.securityStatus) && (
        <span className="relative z-10 inline-flex">
          <SecurityShieldBadge
            summary={repo.securitySummary}
            status={repo.securityStatus as import('./security/types').ScanStatus}
            onClick={() => onAction(repo.id, 'security')}
          />
        </span>
      )}
    </>
  );
}

/** Drag-and-drop wiring shared by every card style. */
export function useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled }: Pick<RepoCardProps, 'repo' | 'index' | 'moveRepo' | 'onDrop' | 'isDndEnabled'>) {
  const ref = useRef<HTMLDivElement>(null);

  const [{ isDragging }, drag, preview] = useDrag({
    type: 'REPO_CARD',
    item: { id: repo.id, index },
    canDrag: () => !!isDndEnabled,
    collect: (monitor) => ({
      isDragging: monitor.isDragging(),
    }),
    end: () => { onDrop?.(); },
  });

  const [{ isOver }, drop] = useDrop({
    accept: 'REPO_CARD',
    canDrop: () => !!isDndEnabled,
    hover: (item: { id: string; index: number }) => {
      if (!ref.current || item.index === index) return;
      moveRepo(item.index, index);
      item.index = index;
    },
    collect: (monitor) => ({
      isOver: monitor.isOver(),
    }),
  });

  preview(drop(ref));
  return { ref, drag, isDragging, isOver };
}

function RepoCardComponent({ repo, index, onAction, moveRepo, onDrop, isLoading, isPinned, isFrozen, isDndEnabled, syncError, prDisplayFields, onPRLoaded }: Readonly<RepoCardProps>) {
  const statusInfo = statusConfig[repo.status] || defaultStatus;
  const StatusIcon = statusInfo.icon;
  const { ref, drag, isDragging, isOver } = useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled });

  return (
    <div
      ref={ref}
      style={{ opacity: isDragging ? 0.5 : 1 }}
      data-repo-card={repo.id}
      className={cardClassName(statusInfo.borderColor, !!isPinned, isOver, !!isFrozen)}
    >
      {isFrozen && (
        <span className="absolute -top-2 left-3 z-10 rounded-sm bg-[var(--arc-accent-cyan)] px-1.5 text-[10px] font-semibold leading-4 tracking-wide text-[var(--arc-bg-deep)]">❄ FROZEN</span>
      )}
      <button
        type="button"
        aria-label={`Open ${repo.name} details`}
        onClick={() => onAction(repo.id, 'detail')}
        className="absolute inset-0 rounded-md"
      />
      {/* Row 1: drag handle / pin + name + kebab menu */}
      <div className="flex items-center gap-1.5 mb-0.5">
        <RepoCardHandle isDndEnabled={isDndEnabled} isPinned={isPinned} dragRef={drag} onPin={() => onAction(repo.id, 'pin')} />
        <h3 className="text-[var(--arc-text-primary)] text-sm font-semibold truncate flex-1" title={repo.path}>{repo.name}</h3>
        <CardDocsControls repoId={repo.id} hasDocs={repo.hasDocs} />
        <FreezeButton isFrozen={!!isFrozen} onFreeze={() => onAction(repo.id, 'freeze')} />
        <div className="relative z-10">
          <CantripMenu repoId={repo.id} repoName={repo.name} />
        </div>
      </div>

      {/* Row 2: status icon + branch */}
      <div className="flex items-center gap-2 mb-[var(--arc-density-card-gap)]">
        <div className="w-[22px] shrink-0" />
        <div className={`inline-flex items-center p-0.5 rounded-sm ${statusInfo.bgColor} ${statusInfo.color} border ${statusInfo.borderColor}`} title={statusInfo.label}>
          <StatusIcon className="w-3 h-3" />
        </div>
        <div className="flex items-center gap-1 text-[var(--arc-text-primary)] text-xs min-w-0">
          <GitBranch className="w-3 h-3 text-[var(--arc-accent-purple)] shrink-0" />
          <span className="truncate">{repo.branch}</span>
        </div>
        <WorktreeBadge repo={repo} />
        <HttpsBadge repo={repo} isLoading={isLoading} onAction={onAction} />
        <SyncErrorNote syncError={syncError} />
      </div>

      {/* Row 3: compact info pills */}
      <div className="flex flex-wrap items-center gap-1.5 mb-[var(--arc-density-card-gap)] pl-[22px] text-[11px]">
        <VersionChip repo={repo} />
        <div className={`${CHIP_BASE} text-[var(--arc-text-secondary)] bg-[var(--arc-bg-alt)]`} title="Last commit">
          <GitCommit className={`${CHIP_ICON} text-[var(--arc-accent-blue)]`} />
          <span>{repo.lastCommit}</span>
        </div>
        <div className={`${CHIP_BASE} text-[var(--arc-text-secondary)] bg-[var(--arc-bg-alt)]`} title="Last pull">
          <Clock className={`${CHIP_ICON} text-[var(--arc-accent-blue)]`} />
          <span>{repo.lastPull}</span>
        </div>
        <RepoCountChips repo={repo} onAction={onAction} />
      </div>

      {/* Row 4: action buttons */}
      <div className="flex gap-1.5 pl-[22px] relative z-10">
        <RepoActions repo={repo} isLoading={isLoading} onAction={onAction} />
      </div>

      {/* Footer: PR strip. Only GitHub repos can have one, and the row collapses
          entirely when there is no open PR — a divider that separates nothing
          from nothing is just a line to skip past on every card. */}
      {repo.isGitHub && (
        <div className="relative z-10 border-t border-[var(--arc-text-muted)]/20 mt-[var(--arc-density-card-gap)] pt-1.5 pl-[22px] min-h-[20px] flex items-center empty:hidden">
          <PRBadge repoId={repo.id} isGitHub={repo.isGitHub} branch={repo.branch} displayFields={prDisplayFields} onPRLoaded={onPRLoaded} hideWhenEmpty />
        </div>
      )}
    </div>
  );
}

// RepoCard renders inside long repo lists; memoizing prevents every card from
// re-rendering when unrelated parent state (sorting, filtering, sibling
// updates) changes. The list-driving callbacks (onAction, moveRepo) are
// memoized with useCallback at the source in useRepoWorkspace, so the default
// shallow prop comparison is effective.
export const RepoCard = memo(RepoCardComponent);
