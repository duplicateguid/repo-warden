import { GitBranch, GitCommit, Clock } from 'lucide-react';
import { memo, useId } from 'react';
import { PRBadge } from './PRBadge';
import { CantripMenu } from './CantripMenu';
import { CardDocsControls } from './DocsControls';
import { RebaseAssistNote } from './RebaseAssistNote';
import { defaultStatus, statusConfig } from './repoStatus';
import {
  BlockedBand,
  BlockedDescription,
  BlockedNotes,
  CHIP_BASE,
  CHIP_ICON,
  FreezeButton,
  HttpsBadge,
  RepoActions,
  RepoCardHandle,
  RepoCountChips,
  RepoErrorNotes,
  VersionChip,
  WorktreeBadge,
} from './repoCardParts';
import type { RepoCardProps } from './repoCardTypes';
import { useRepoCardDnd } from './useRepoCardDnd';
import { syncBlockText } from '../lib/syncBlock';

export type { RepoCardProps, RepoStatus, Repository, WorktreeInfo } from './repoCardTypes';

function cardBorderColor(statusBorder: string, isPinned: boolean): string {
  if (isPinned) return 'border-[var(--arc-accent-gold)]/60';
  return statusBorder;
}

function cardRing(isPinned: boolean): string {
  if (isPinned) return 'ring-1 ring-[var(--arc-accent-gold)]/30';
  return '';
}

const FROZEN_HATCH = 'bg-[repeating-linear-gradient(135deg,transparent_0_6px,color-mix(in_srgb,var(--arc-accent-cyan)_6%,transparent)_6px_7px)]';
const FROZEN_BORDER = 'border-dashed border-[var(--arc-accent-cyan)]/60';
const FROZEN_RAIL = 'shadow-[inset_3px_0_0_var(--arc-accent-cyan)]';

function frozenClasses(isFrozen: boolean, isPinned: boolean): string {
  if (!isFrozen) return '';
  return isPinned ? `${FROZEN_RAIL} ${FROZEN_HATCH}` : `${FROZEN_BORDER} ${FROZEN_HATCH}`;
}

const CARD_BASE = 'group relative rounded-md border cursor-pointer bg-[var(--arc-bg-surface)] p-[var(--arc-density-card-pad)] transition-[background-color,border-color,box-shadow] duration-[var(--arc-duration-base)] ease-[var(--arc-ease-out)]';
/** A red frame, also while hovered, pinned or frozen. No hover tint: the red headline is not readable on it in every theme. */
const BLOCKED_FRAME = 'border-[var(--arc-accent-red)] ring-1 ring-[var(--arc-accent-red)]';

function blockedClassName(isOver: boolean, isFrozen: boolean): string {
  const frame = isOver ? 'border-[var(--arc-accent-red)] ring-2 ring-[var(--arc-accent-cyan)]' : BLOCKED_FRAME;
  return `${CARD_BASE} ${frame} ${isFrozen ? FROZEN_HATCH : ''}`;
}

function cardClassName(statusBorder: string, isPinned: boolean, isOver: boolean, isFrozen = false): string {
  const overRing = isOver
    ? 'ring-2 ring-[var(--arc-accent-cyan)] shadow-2xl shadow-[var(--arc-accent-cyan)]/40'
    : 'hover:border-[var(--arc-accent-cyan)]/60 hover:bg-[var(--arc-bg-hover)]/40';
  // Flat surface, not a gradient: the card is a data container read at a glance,
  // and a two-stop fill behind small type only makes the contrast vary down the
  // card. Depth comes from the border and the hover tint instead.
  return `${CARD_BASE} ${cardBorderColor(statusBorder, isPinned)} ${overRing} ${cardRing(isPinned)} ${frozenClasses(isFrozen, isPinned)}`;
}

function RepoCardComponent({ repo, index, onAction, moveRepo, onDrop, isLoading, isPinned, isFrozen, isDndEnabled, syncError, prDisplayFields, onPRLoaded }: Readonly<Omit<RepoCardProps, 'ordinal'>>) {
  const statusInfo = statusConfig[repo.status] || defaultStatus;
  const StatusIcon = statusInfo.icon;
  const blocked = syncBlockText(repo);
  const blockedId = useId();
  const { ref, drag, isDragging, isOver } = useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled });

  return (
    <div
      ref={ref}
      style={{ opacity: isDragging ? 0.5 : 1 }}
      data-repo-card={repo.id}
      data-blocked={blocked ? true : undefined}
      className={blocked ? blockedClassName(isOver, !!isFrozen) : cardClassName(statusInfo.borderColor, !!isPinned, isOver, !!isFrozen)}
    >
      {isFrozen && (
        <span className="absolute -top-2 left-3 z-10 rounded-sm bg-[var(--arc-accent-cyan)] px-1.5 text-[10px] font-semibold leading-4 tracking-wide text-[var(--arc-bg-deep)]">❄ FROZEN</span>
      )}
      <button
        type="button"
        aria-label={`Open ${repo.name} details`}
        aria-describedby={blocked && blockedId}
        onClick={() => onAction(repo.id, 'detail')}
        className="absolute inset-0 rounded-md"
      />
      <BlockedDescription id={blockedId} repo={repo} />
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

      {blocked && (
        <div className="mb-[var(--arc-density-card-gap)] mt-1 flex flex-col gap-1">
          <BlockedBand />
          <p className="pl-[22px] text-xs font-semibold text-[var(--arc-accent-red)]">{blocked.headline}</p>
          <BlockedNotes repo={repo} className="items-start pl-[22px]" />
        </div>
      )}

      <RebaseAssistNote repoId={repo.id} className="mb-[var(--arc-density-card-gap)] ml-[22px]" />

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
        <RepoErrorNotes repo={repo} syncError={syncError} />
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

// Cards sit in long lists; memoizing keeps a card from re-rendering when another
// one, or unrelated parent state, changes. It holds because the callbacks are
// stable at the source, in useRepoWorkspace: they read the list from a ref.
const MemoizedCard = memo(RepoCardComponent);

/**
 * The Ledger card. It does not draw its ordinal, so the ordinal stops here: it
 * changes for every card that another one passes when the list is sorted again.
 */
export function RepoCard({ ordinal: _ordinal, ...card }: Readonly<RepoCardProps>) {
  return <MemoizedCard {...card} />;
}
