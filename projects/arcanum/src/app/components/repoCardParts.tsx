import { GitMerge, Terminal, Upload, Download, AlertCircle, GripVertical, Loader2, Pin, PinOff, RotateCcw, AlertTriangle, Globe, Tag, Snowflake, Lock } from 'lucide-react';
import type { ConnectDragSource } from 'react-dnd';
import { api } from '../api/client';
import { OpenInEditorButton } from './OpenInEditorButton';
import { SecurityShieldBadge } from './security/SecurityShieldBadge';
import { useAppearance } from '../context/AppearanceContext';
import { StateGlyph } from './familiar/StateGlyph';
import { STATE_META } from './familiar/stateMeta';
import { worktreeSummary, type Repository } from './repoCardTypes';
import { BLOCKED_LABEL, firstFiles, syncBlockText } from '../lib/syncBlock';

/** Chip text size. The Tarot paper face raises it through --arc-chip-size (skins/tarot.css). */
const CHIP_TEXT = 'text-[length:var(--arc-chip-size,11px)]';
/**
 * Shared geometry for the compact metadata pills in row 3 and for the worktree /
 * protocol badges. Keeping one string means a pill added later cannot drift into
 * its own padding, radius, or icon size.
 */
export const CHIP_BASE = 'inline-flex items-center gap-1 px-2 py-1 rounded-sm leading-tight whitespace-nowrap';
/** Icon size used inside every chip. */
export const CHIP_ICON = 'w-3 h-3 shrink-0';

function isProtectedBranch(branch: string): boolean {
  const lower = branch.toLowerCase();
  return lower === 'main' || lower === 'master' || lower.startsWith('release/');
}

export const FROZEN_LABEL_OFF = 'Freeze (exclude from auto-sync)';
export const FROZEN_LABEL_ON = 'Frozen — click to resume auto-sync';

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
      <OpenInEditorButton
        open={() => api.openRepoInEditor(repo.id)}
        iconOnly
        className={bare ? `${BARE_BASE} text-[var(--arc-accent-cyan)]` : BOXED_NEUTRAL}
        iconClassName={icon}
      />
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

function ErrorNote({ text, detail }: Readonly<{ text: string; detail?: string }>) {
  if (!detail) return null;
  return (
    <div className="flex items-center gap-1 text-[var(--arc-accent-red)]" title={detail}>
      <AlertTriangle className="w-3 h-3" />
      <span className={CHIP_TEXT}>{text}</span>
    </div>
  );
}

/** What went wrong with the repository, with git's message as the tooltip. */
export function RepoErrorNotes({ repo, syncError }: Readonly<{ repo: Repository; syncError?: string }>) {
  return (
    <>
      <ErrorNote text="cannot be read" detail={repo.error} />
      <ErrorNote text="sync failed" detail={syncError} />
    </>
  );
}

/** The solid red band that marks a repository that cannot be synced. */
export function BlockedBand({ className = '' }: Readonly<{ className?: string }>) {
  return (
    <div data-testid="blocked-band" className={`flex w-full items-center justify-center gap-1.5 rounded-sm bg-[var(--arc-accent-red)] px-2 py-1 text-xs font-semibold leading-tight text-[var(--arc-bg-deep)] ${className}`}>
      <Lock aria-hidden="true" className={CHIP_ICON} />
      {BLOCKED_LABEL}
    </div>
  );
}

const CARD_FILES = 2;

/** A path in the width there is: the folder is cut before the file name. */
function FilePath({ path }: Readonly<{ path: string }>) {
  const nameAt = path.lastIndexOf('/', path.length - 2) + 1;
  return (
    <span data-testid="blocked-file" className="flex min-w-0 max-w-full">
      {nameAt > 0 && <span className="min-w-0 shrink-[999] truncate">{path.slice(0, nameAt)}</span>}
      <span className="min-w-0 truncate">{path.slice(nameAt)}</span>
    </span>
  );
}

/** The files that stop a sync, what to do about them and since when. */
export function BlockedNotes({ repo, className = '' }: Readonly<{ repo: Repository; className?: string }>) {
  const text = syncBlockText(repo);
  if (!text || !repo.syncBlocked) return null;
  const { shown, more } = firstFiles(repo.syncBlocked, CARD_FILES);
  return (
    <div className={`flex min-w-0 flex-col gap-0.5 ${CHIP_TEXT} leading-tight text-[var(--arc-text-secondary)] ${className}`}>
      {!text.gone && (
        <div className="flex w-full min-w-0 flex-col font-mono text-[11px] [align-items:inherit]">
          {shown.map((path) => <FilePath key={path} path={path} />)}
          {more > 0 && <span>+{more} more</span>}
        </div>
      )}
      <p className="font-medium text-[var(--arc-text-primary)]">{text.action}</p>
      <p className="max-w-full break-words text-[var(--arc-text-muted)]">{text.since}</p>
    </div>
  );
}

/** The blocked state in one sentence, for the `aria-describedby` of the button that opens the card. */
export function BlockedDescription({ id, repo }: Readonly<{ id: string; repo: Repository }>) {
  const text = syncBlockText(repo);
  if (!text) return null;
  return <span id={id} hidden>{`${BLOCKED_LABEL}: ${text.headline}. ${text.action}.`}</span>;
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

/** Ahead / behind / uncommitted counts and the security shield. `hideBehind` is for a card that says it elsewhere. */
export function RepoCountChips({ repo, onAction, hideBehind = false }: Readonly<{ repo: Repository; onAction: (repoId: string, action: string) => void; hideBehind?: boolean }>) {
  return (
    <>
      {repo.ahead > 0 && (
        <div className={`${CHIP_BASE} text-[var(--arc-accent-cyan)] bg-[var(--arc-accent-cyan)]/10 border border-[var(--arc-accent-cyan)]/30`} title={`${repo.ahead} commits ahead of remote`}>
          <Upload className={CHIP_ICON} />
          <span>{repo.ahead}↑</span>
        </div>
      )}
      {repo.behind > 0 && !hideBehind && (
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
