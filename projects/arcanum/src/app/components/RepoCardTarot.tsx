import { createContext, memo, useContext, useId } from 'react';
import { cn } from '@loom/utils';
import { Flame, GitBranch, Lock, Pin, PinOff, Snowflake, Sparkle, Thermometer } from 'lucide-react';
import { PRBadge } from './PRBadge';
import { CantripMenu } from './CantripMenu';
import { CardDocsControls, SERVE_TONE_CYAN } from './DocsControls';
import { RepoSigil, SigilRays } from './RepoSigil';
import { FrostOverlay } from './FrostOverlay';
import { FeverOverlay, type SickLevel } from './FeverOverlay';
import { RebaseAssistNote } from './RebaseAssistNote';
import { EntityCard } from '../skins/primitives/EntityCard';
import {
  BlockedBand,
  BlockedDescription,
  BlockedNotes,
  HttpsBadge,
  RepoActions,
  RepoCardHandle,
  RepoCountChips,
  RepoErrorNotes,
  VersionChip,
  WorktreeBadge,
  FROZEN_LABEL_OFF,
  FROZEN_LABEL_ON,
} from './repoCardParts';
import type { RepoCardProps, RepoStatus } from './repoCardTypes';
import { useRepoCardDnd } from './useRepoCardDnd';
import { defaultStatus, statusConfig } from './repoStatus';
import { romanNumeral } from '../lib/sigil';
import { resolveCardLabel } from '../lib/repoLabel';
import { syncBlockText } from '../lib/syncBlock';
import { useAppearance } from '../context/AppearanceContext';
import { useRepoLabels } from '../context/RepoLabelsContext';

const FROZEN_TITLE = 'The Sleeper';
const SYNCING_TITLE = 'The Wheel';
const UNKNOWN_TITLE = 'The Veiled';
const STATE_INK = 'text-[var(--arc-accent-cyan)]';
const SICK_TITLES: Record<SickLevel, string> = { high: 'The Ailing', critical: 'The Afflicted' };
const SICK_INK: Record<SickLevel, string> = { high: 'text-[var(--arc-accent-orange)]', critical: 'text-[var(--arc-accent-red)]' };
const SICK_LABELS: Record<SickLevel, string> = { high: 'High vulnerabilities', critical: 'Critical vulnerabilities' };

const STATUS_TITLES: Record<RepoStatus, string> = {
  clean: 'The Still',
  uncommitted: 'The Unwritten',
  ahead: 'The Herald',
  behind: 'The Wanderer',
  diverged: 'The Crossroads',
  conflict: 'The Tower',
  missing: UNKNOWN_TITLE,
  unreadable: 'The Silent',
};

/**
 * How sick a repository is: critical when it has any critical vulnerability,
 * high when it has any high one, otherwise not sick.
 */
export function sickLevel(summary: RepoCardProps['repo']['securitySummary']): SickLevel | undefined {
  if (!summary) return undefined;
  if (summary.critical > 0) return 'critical';
  return summary.high > 0 ? 'high' : undefined;
}

/** The italic title under the repo name. Syncing wins over frozen, frozen over sick, sick over git status. */
export function tarotTitle(status: string, isFrozen: boolean, isLoading: boolean, sick?: SickLevel): string {
  if (isLoading) return SYNCING_TITLE;
  if (isFrozen) return FROZEN_TITLE;
  if (sick) return SICK_TITLES[sick];
  return STATUS_TITLES[status as RepoStatus] ?? UNKNOWN_TITLE;
}

/** Text colour class for the sigil and title, following the same precedence as the title. */
export function tarotInk(status: string, isFrozen: boolean, isLoading: boolean, sick?: SickLevel): string {
  if (isLoading || isFrozen) return STATE_INK;
  if (sick) return SICK_INK[sick];
  return (statusConfig[status] ?? defaultStatus).color;
}

// The wand and Serve docs buttons fade in on hover on the Ledger card; on paper every action is always shown.
const ACTIONS_ALWAYS = '[&>button]:opacity-100';
const BARE_ACTION = 'flex h-6 w-6 shrink-0 items-center justify-center rounded-sm hover:bg-[var(--arc-border)]/50 transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)]';
const BARE_ICON = 'h-4 w-4';
const GOLD_INK = 'text-[var(--arc-accent-gold)]';
const MUTED_INK = 'text-[var(--arc-text-muted)]';
// Hover motion lives in skins/tarot-cards.css; a syncing sigil keeps its own spin and a frozen one stays still.
const SIGIL_BREATHE = 'arc-sigil-breathe';
const PIN_LABEL = 'Pin to top';
const UNPIN_LABEL = 'Unpin';

const OrdinalContext = createContext(0);

/** The card's position in its grid. Reads it from context, so that a card that only moved renders just this. */
function CardNumeral() {
  return romanNumeral(useContext(OrdinalContext));
}

/** The mark between the two numerals: a thermometer or flame when sick, a star when pinned, a snowflake when frozen. */
function CornerMark({ pinned, frozen, sick }: Readonly<{ pinned: boolean; frozen: boolean; sick?: SickLevel }>) {
  if (sick) {
    const Mark = sick === 'critical' ? Flame : Thermometer;
    return <Mark aria-label={SICK_LABELS[sick]} className={`h-3 w-3 ${SICK_INK[sick]}`} />;
  }
  if (pinned) return <Sparkle aria-label="Pinned" className={`h-3 w-3 ${GOLD_INK}`} />;
  if (frozen) return <Snowflake aria-label="Frozen" className={`h-3 w-3 ${STATE_INK}`} />;
  return <span />;
}

const BLOCKED_INK = 'text-[var(--arc-accent-red)]';
const BLOCKED_FRAME = 'border-[var(--arc-accent-red)] outline-[var(--arc-accent-red)]/60';

interface ArchArtProps {
  name: string;
  ink: string;
  blocked: boolean;
  frozen: boolean;
  loading: boolean;
}

/** What the arch shows: the repository's sigil, or a lock when it cannot be synced and no sync is running. */
function ArchArt({ name, ink, blocked, frozen, loading }: Readonly<ArchArtProps>) {
  if (blocked && !loading) return <Lock aria-hidden="true" data-testid="blocked-lock" className={`h-16 w-16 ${BLOCKED_INK}`} strokeWidth={1.75} />;
  return (
    <div className="relative h-[6.5rem] w-[6.5rem]">
      <SigilRays className={`arc-sigil-rays absolute -inset-2 ${GOLD_INK}`} />
      <RepoSigil name={name} spinning={loading} className={`relative h-full w-full ${loading || frozen ? '' : SIGIL_BREATHE} ${ink}`} />
    </div>
  );
}

/** The branch, and beside it how far a blocked repository is behind, or else the last pull. */
function BranchLine({ repo, blocked }: Readonly<{ repo: RepoCardProps['repo']; blocked: boolean }>) {
  const behind = blocked && repo.behind > 0;
  return (
    <div className="flex w-full min-w-0 items-center justify-center gap-1 text-[13px] text-[var(--arc-text-secondary)]">
      <GitBranch className="h-3 w-3 shrink-0 text-[var(--arc-accent-purple)]" />
      <span className="truncate">{repo.branch}</span>
      <span className="shrink-0 text-[var(--arc-text-muted)]" title={behind ? 'Commits behind the remote' : 'Last pull'}>· {behind ? `${repo.behind} behind` : repo.lastPull}</span>
    </div>
  );
}

function BareToggle({ label, active, activeInk, onClick, children }: Readonly<{ label: string; active: boolean; activeInk: string; onClick: () => void; children: React.ReactNode }>) {
  return (
    <button type="button" aria-label={label} aria-pressed={active} title={label} onClick={onClick} className={`${BARE_ACTION} ${active ? activeInk : MUTED_INK}`}>
      {children}
    </button>
  );
}

/*
 * The whole card opens the details. The frame after it is positioned, so without
 * a z-index of its own this button would sit under the frame and only the card's
 * outer rim would be clickable. The action rows stay above it at z-10.
 */
const DETAIL_HIT_AREA = 'absolute inset-0 z-[1] rounded-lg';

function RepoCardTarotComponent({ repo, index, onAction, moveRepo, onDrop, isLoading, isPinned, isFrozen, isDndEnabled, syncError, prDisplayFields, onPRLoaded }: Readonly<Omit<RepoCardProps, 'ordinal'>>) {
  const { ref, drag, isDragging, isOver } = useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled });
  const frozen = !!isFrozen;
  const loading = !!isLoading;
  const pinned = !!isPinned;
  const blocked = syncBlockText(repo);
  const blockedId = useId();
  // One look at a time, the most urgent. The chips and the freeze button still tell the rest.
  const iced = frozen && !blocked;
  const sick = frozen || blocked ? undefined : sickLevel(repo.securitySummary);
  const ink = tarotInk(repo.status, frozen, loading, sick);
  const numeralInk = pinned ? GOLD_INK : MUTED_INK;
  const { appearance } = useAppearance();
  const { labels } = useRepoLabels();
  const stateLabel = (statusConfig[repo.status] ?? defaultStatus).label;
  const label = resolveCardLabel(labels[repo.id], tarotTitle(repo.status, frozen, loading, sick), {
    custom: appearance.labelCustom,
    ai: appearance.labelAi,
    state: appearance.labelState,
  });

  const caption = blocked ? (
    <p className={`w-full break-words text-[0.88em] font-semibold leading-tight ${BLOCKED_INK}`}>{blocked.headline}</p>
  ) : label && (
    <p
      data-label-source={label.source}
      className={`w-full truncate text-[0.88em] italic leading-tight ${ink}`}
      title={label.source === 'state' ? stateLabel : `${label.text} · ${stateLabel}`}
    >
      {label.text}
    </p>
  );

  // The card is paper wherever it is drawn (Settings previews it under either skin).
  // `text-inherit` leaves the colour of the surroundings to whatever sets none of its own.
  return (
    <EntityCard
      ref={ref}
      paper
      interactive
      style={{ opacity: isDragging ? 0.5 : 1 }}
      data-repo-card={repo.id}
      data-card-style="tarot"
      data-pinned={pinned || undefined}
      data-frozen={iced || undefined}
      data-blocked={blocked ? true : undefined}
      data-sick={sick}
      className={cn('text-inherit', isOver && 'ring-2 ring-[var(--arc-accent-cyan)]')}
      name={repo.name}
      nameTitle={repo.path}
      caption={caption}
      frameClassName={blocked && BLOCKED_FRAME}
      banner={blocked && <BlockedBand className="relative -mt-6" />}
      numeral={<CardNumeral />}
      numeralClassName={numeralInk}
      corner={isDndEnabled ? <RepoCardHandle isDndEnabled isPinned={isPinned} dragRef={drag} onPin={() => onAction(repo.id, 'pin')} /> : undefined}
      mark={<CornerMark pinned={pinned} frozen={frozen} sick={sick} />}
      art={<ArchArt name={repo.name} ink={ink} blocked={!!blocked} frozen={frozen} loading={loading} />}
      underlay={
        <button
          type="button"
          aria-label={`Open ${repo.name} details`}
          aria-describedby={blocked && blockedId}
          onClick={() => onAction(repo.id, 'detail')}
          className={DETAIL_HIT_AREA}
        />
      }
      overlay={
        <>
          <BlockedDescription id={blockedId} repo={repo} />
          {iced && <FrostOverlay />}
          {sick && <FeverOverlay level={sick} />}
        </>
      }
    >
      <BranchLine repo={repo} blocked={!!blocked} />
      <BlockedNotes repo={repo} className="w-full items-center" />
      <RebaseAssistNote repoId={repo.id} className="w-full justify-center" />

      <div className="flex flex-wrap items-center justify-center gap-1 text-[13px]">
        <VersionChip repo={repo} />
        <WorktreeBadge repo={repo} />
        <HttpsBadge repo={repo} isLoading={isLoading} onAction={onAction} />
        <RepoCountChips repo={repo} onAction={onAction} hideBehind={!!blocked} />
        <RepoErrorNotes repo={repo} syncError={syncError} />
      </div>

      <div className="flex-1" />

      <div className={`relative z-10 flex flex-wrap items-center justify-center ${ACTIONS_ALWAYS}`}>
        <RepoActions repo={repo} isLoading={isLoading} onAction={onAction} variant="bare" />
        <CardDocsControls repoId={repo.id} hasDocs={repo.hasDocs} tone={SERVE_TONE_CYAN} />
        <CantripMenu repoId={repo.id} repoName={repo.name} trigger="wand" />
        <BareToggle label={frozen ? FROZEN_LABEL_ON : FROZEN_LABEL_OFF} active={frozen} activeInk={STATE_INK} onClick={() => onAction(repo.id, 'freeze')}>
          <Snowflake className={BARE_ICON} />
        </BareToggle>
        {!isDndEnabled && (
          <BareToggle label={pinned ? UNPIN_LABEL : PIN_LABEL} active={pinned} activeInk={GOLD_INK} onClick={() => onAction(repo.id, 'pin')}>
            {pinned ? <Pin className={BARE_ICON} /> : <PinOff className={BARE_ICON} />}
          </BareToggle>
        )}
      </div>

      {repo.isGitHub && (
        <div className="relative z-10 flex min-h-[20px] w-full items-center justify-center border-t border-[var(--arc-text-muted)]/20 pt-1.5 empty:hidden">
          <PRBadge repoId={repo.id} isGitHub={repo.isGitHub} branch={repo.branch} displayFields={prDisplayFields} onPRLoaded={onPRLoaded} hideWhenEmpty />
        </div>
      )}
    </EntityCard>
  );
}

const MemoizedCard = memo(RepoCardTarotComponent);

/**
 * The Tarot card. Its ordinal changes for every card that another one passes when
 * the list is sorted again, so it goes around the memoized card, not through it.
 */
export function RepoCardTarot({ ordinal = 0, ...card }: Readonly<RepoCardProps>) {
  return (
    <OrdinalContext.Provider value={ordinal}>
      <MemoizedCard {...card} />
    </OrdinalContext.Provider>
  );
}
