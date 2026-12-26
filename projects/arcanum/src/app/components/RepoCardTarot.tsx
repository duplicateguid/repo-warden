import { memo } from 'react';
import { Flame, GitBranch, Pin, PinOff, Snowflake, Sparkle, Thermometer } from 'lucide-react';
import { PRBadge } from './PRBadge';
import { CantripMenu } from './CantripMenu';
import { CardDocsControls, SERVE_TONE_CYAN } from './DocsControls';
import { RepoSigil, SigilRays } from './RepoSigil';
import { FrostOverlay } from './FrostOverlay';
import { FeverOverlay, type SickLevel } from './FeverOverlay';
import {
  HttpsBadge,
  RepoActions,
  RepoCardHandle,
  RepoCountChips,
  SyncErrorNote,
  VersionChip,
  WorktreeBadge,
  FROZEN_LABEL_OFF,
  FROZEN_LABEL_ON,
  defaultStatus,
  statusConfig,
  useRepoCardDnd,
  type RepoCardProps,
  type RepoStatus,
} from './RepoCard';
import { romanNumeral } from '../lib/sigil';
import { resolveCardLabel } from '../lib/repoLabel';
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

// The frame is drawn in the paper's ink (skins/tarot.css remaps the tokens inside .arc-paper).
const FRAME_INK = 'border-[var(--arc-text-primary)]/80';

/**
 * The paper face. Its colours, pinned rim, frozen fade, fever and hover edge are in
 * skins/tarot.css; the card never moves on hover, only its sigil does.
 */
function outerClassName(isOver: boolean): string {
  const over = isOver ? 'ring-2 ring-[var(--arc-accent-cyan)]' : '';
  return `arc-paper arc-paper-card group relative h-full min-h-[23rem] rounded-lg p-1.5 cursor-pointer transition-[border-color,box-shadow] duration-[var(--arc-duration-base)] ease-[var(--arc-ease-out)] ${over}`;
}

const CORNERS = ['top-1 left-1', 'top-1 right-1 rotate-90', 'bottom-1 right-1 rotate-180', 'bottom-1 left-1 -rotate-90'];

/** The four printed corner ornaments of the frame. */
function FrameCorners() {
  return (
    <>
      {CORNERS.map((position) => (
        <svg key={position} aria-hidden="true" data-testid="frame-corner" viewBox="0 0 30 30" fill="none" stroke="currentColor" strokeWidth={1.3} className={`pointer-events-none absolute h-6 w-6 text-[var(--arc-text-primary)]/80 ${position}`}>
          <path d="M2 28V10a8 8 0 0 1 8-8h18" />
          <path d="M6 24V12a6 6 0 0 1 6-6h12" />
          <circle cx="12.5" cy="12.5" r="1.4" fill="currentColor" stroke="none" />
        </svg>
      ))}
    </>
  );
}

// The wand and Serve docs buttons fade in on hover on the Ledger card; on paper every action is always shown.
const ACTIONS_ALWAYS = '[&>button]:opacity-100';
const BARE_ACTION = 'flex h-6 w-6 shrink-0 items-center justify-center rounded-sm hover:bg-[var(--arc-border)]/50 transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)]';
const BARE_ICON = 'h-4 w-4';
const GOLD_INK = 'text-[var(--arc-accent-gold)]';
const MUTED_INK = 'text-[var(--arc-text-muted)]';
// No synthesised bold: a single-weight face such as IM Fell English smears when faked.
const CARD_FONT = 'font-[family-name:var(--arc-card-font)] [font-synthesis-weight:none]';
// Hover motion lives in skins/tarot.css; a syncing sigil keeps its own spin and a frozen one stays still.
const SIGIL_BREATHE = 'arc-sigil-breathe';
const PIN_LABEL = 'Pin to top';
const UNPIN_LABEL = 'Unpin';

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

function RepoCardTarotComponent({ repo, index, onAction, moveRepo, onDrop, isLoading, isPinned, isFrozen, isDndEnabled, syncError, prDisplayFields, onPRLoaded, ordinal }: Readonly<RepoCardProps>) {
  const { ref, drag, isDragging, isOver } = useRepoCardDnd({ repo, index, moveRepo, onDrop, isDndEnabled });
  const frozen = !!isFrozen;
  const loading = !!isLoading;
  const pinned = !!isPinned;
  // A frozen card shows only the frost; its vulnerability chips still say what is wrong.
  const sick = frozen ? undefined : sickLevel(repo.securitySummary);
  const ink = tarotInk(repo.status, frozen, loading, sick);
  const numeralInk = pinned ? GOLD_INK : MUTED_INK;
  const numeral = romanNumeral(ordinal ?? 0);
  const { appearance } = useAppearance();
  const { labels } = useRepoLabels();
  const stateLabel = (statusConfig[repo.status] ?? defaultStatus).label;
  const label = resolveCardLabel(labels[repo.id], tarotTitle(repo.status, frozen, loading, sick), {
    custom: appearance.labelCustom,
    ai: appearance.labelAi,
    state: appearance.labelState,
  });

  return (
    <div
      ref={ref}
      style={{ opacity: isDragging ? 0.5 : 1 }}
      data-repo-card={repo.id}
      data-card-style="tarot"
      data-pinned={pinned || undefined}
      data-frozen={frozen || undefined}
      data-sick={sick}
      className={outerClassName(isOver)}
    >
      <button
        type="button"
        aria-label={`Open ${repo.name} details`}
        onClick={() => onAction(repo.id, 'detail')}
        className={DETAIL_HIT_AREA}
      />
      <div className={`relative flex h-full flex-col items-center gap-2 rounded-sm border-2 ${FRAME_INK} px-3 pt-3 pb-3 text-center outline outline-1 -outline-offset-[6px] outline-[var(--arc-text-primary)]/50`}>
        <FrameCorners />
        <div className={`flex w-full items-center justify-between ${CARD_FONT} text-[13px] leading-none ${numeralInk}`}>
          {isDndEnabled
            ? <RepoCardHandle isDndEnabled isPinned={isPinned} dragRef={drag} onPin={() => onAction(repo.id, 'pin')} />
            : <span>{numeral}</span>}
          <CornerMark pinned={pinned} frozen={frozen} sick={sick} />
          <span>{numeral}</span>
        </div>

        <div data-testid="sigil-arch" className="arc-arch grid h-[9.25rem] w-[8.75rem] shrink-0 place-items-center">
          <div className="relative h-[6.5rem] w-[6.5rem]">
            <SigilRays className={`arc-sigil-rays absolute -inset-2 ${GOLD_INK}`} />
            <RepoSigil name={repo.name} spinning={loading} className={`relative h-full w-full ${loading || frozen ? '' : SIGIL_BREATHE} ${ink}`} />
          </div>
        </div>

        <div className={`flex w-full flex-col items-center gap-1 ${CARD_FONT} text-[length:var(--arc-card-font-size)]`}>
          <h3 className="w-full truncate text-[1em] font-semibold tracking-wide text-[var(--arc-text-primary)]" title={repo.path}>{repo.name}</h3>
          {label && (
            <p
              data-label-source={label.source}
              className={`w-full truncate text-[0.88em] italic leading-tight ${ink}`}
              title={label.source === 'state' ? stateLabel : `${label.text} · ${stateLabel}`}
            >
              {label.text}
            </p>
          )}
        </div>
        <div className={`h-px w-3/5 border-t ${FRAME_INK}`} />

        <div className="flex w-full min-w-0 items-center justify-center gap-1 text-[13px] text-[var(--arc-text-secondary)]">
          <GitBranch className="h-3 w-3 shrink-0 text-[var(--arc-accent-purple)]" />
          <span className="truncate">{repo.branch}</span>
          <span className="shrink-0 text-[var(--arc-text-muted)]" title="Last pull">· {repo.lastPull}</span>
        </div>

        <div className="flex flex-wrap items-center justify-center gap-1 text-[13px]">
          <VersionChip repo={repo} />
          <WorktreeBadge repo={repo} />
          <HttpsBadge repo={repo} isLoading={isLoading} onAction={onAction} />
          <RepoCountChips repo={repo} onAction={onAction} />
          <SyncErrorNote syncError={syncError} />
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
      </div>
      {frozen && <FrostOverlay />}
      {sick && <FeverOverlay level={sick} />}
    </div>
  );
}

export const RepoCardTarot = memo(RepoCardTarotComponent);
