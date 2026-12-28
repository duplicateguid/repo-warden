/** The badges and the detail of one, as every arrangement of the Trophy case draws them. */
import { cn } from '@loom/utils';
import { Check, Circle, Lock } from 'lucide-react';
import { forwardRef } from 'react';
import type { GolemAchievement, GolemTier } from '../api/client';
import {
  badgeStatus, hasNextStep, hasTiers, ladder, nextTier, nowText, percentOf, statusText, TIER_NAMES,
} from '../lib/trophyCase';
import { formatRelativeTime, USAGE_AGE } from '../lib/relativeTime';
import { AchievementMark, ProgressBar } from './golemParts';

export const SECTION_LABEL = 'text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium';
export const CARD = 'rounded-lg border border-[var(--arc-border)] bg-[var(--arc-bg-surface)]';

const PRIMARY_TEXT = 'text-[var(--arc-text-primary)]';
const NOT_EARNED_YET = 'Not earned yet.';
const TOP_REACHED = 'Top tier reached';
const TO_NEXT_TIER = 'Progress to next tier';
const PROGRESS = 'Progress';

/** The colour of a tier, as a border and as a dot. The tier is also always in words. */
export const TIER_BORDER: Record<GolemTier, string> = {
  bronze: 'border-[var(--arc-accent-orange)]',
  silver: 'border-[var(--arc-text-secondary)]',
  gold: 'border-[var(--arc-accent-gold)]',
};
export const TIER_DOT: Record<GolemTier, string> = {
  bronze: 'bg-[var(--arc-accent-orange)]',
  silver: 'bg-[var(--arc-text-secondary)]',
  gold: 'bg-[var(--arc-accent-gold)]',
};

/** An earned achievement without a tier counts as the best there is of it. */
function tierBorder(achievement: GolemAchievement): string {
  if (!achievement.earned) return 'border-[var(--arc-border)]';
  return TIER_BORDER[achievement.tier ?? 'gold'];
}

/** The plugin's badge, or a star. One not earned is faded, its words are not. */
export function BadgeArt({ achievement, size }: Readonly<{ achievement: GolemAchievement; size: 'sm' | 'md' | 'lg' }>) {
  const icon = { sm: 'h-7 w-7', md: 'h-14 w-14', lg: 'h-24 w-24' }[size];
  const star = { sm: 'h-5 w-5', md: 'h-9 w-9', lg: 'h-16 w-16' }[size];
  const tone = achievement.earned ? 'text-[var(--arc-accent-gold)]' : 'text-[var(--arc-text-muted)]';
  return (
    <span className={cn('flex shrink-0 items-center justify-center', icon, !achievement.earned && 'opacity-60')}>
      <AchievementMark achievement={achievement} className={achievement.icon ? icon : star} starClassName={tone} />
    </span>
  );
}

/** The status in words, with a lock before one not started. */
function StatusWords({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  return (
    <span className={cn('flex items-center gap-1 text-[11px] font-semibold', achievement.earned ? PRIMARY_TEXT : 'text-[var(--arc-text-secondary)]')}>
      {badgeStatus(achievement) === 'locked' && <Lock className="h-3 w-3" aria-hidden="true" />}
      {statusText(achievement)}
    </span>
  );
}

interface BadgeButtonProps {
  achievement: GolemAchievement;
  selected: boolean;
  onPick: (id: string) => void;
}

/** One badge of the grid: its art, name and status. */
export function BadgeButton({ achievement, selected, onPick }: Readonly<BadgeButtonProps>) {
  const status = badgeStatus(achievement);
  return (
    <button
      type="button"
      aria-pressed={selected}
      onClick={() => onPick(achievement.id)}
      className={cn(
        'flex h-full w-full flex-col items-center gap-1.5 rounded-lg border p-3 text-center transition-colors duration-[var(--arc-duration-instant)]',
        tierBorder(achievement),
        status === 'locked' && 'border-dashed',
        selected ? 'bg-[var(--arc-bg-hover)] ring-2 ring-[var(--arc-accent-cyan)]' : 'bg-[var(--arc-bg-surface)] hover:bg-[var(--arc-bg-hover)]',
      )}
    >
      <BadgeArt achievement={achievement} size="md" />
      <span className={cn('text-xs font-semibold', status === 'locked' ? 'text-[var(--arc-text-muted)]' : PRIMARY_TEXT)}>{achievement.title}</span>
      <StatusWords achievement={achievement} />
      {hasNextStep(achievement) && <ProgressBar progress={achievement.progress} className="mt-auto w-full shrink-0" />}
    </button>
  );
}

interface BadgeGridProps {
  label: string;
  achievements: ReadonlyArray<GolemAchievement>;
  selectedId: string | null;
  onPick: (id: string) => void;
}

export function BadgeGrid({ label, achievements, selectedId, onPick }: Readonly<BadgeGridProps>) {
  return (
    <ul aria-label={label} className="grid grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))] gap-2">
      {achievements.map((achievement) => (
        <li key={achievement.id}>
          <BadgeButton achievement={achievement} selected={achievement.id === selectedId} onPick={onPick} />
        </li>
      ))}
    </ul>
  );
}

/** When it was earned, or that it is not. Nothing for one earned at an unknown time. */
function EarnedLine({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  if (!achievement.earned) return <p className="text-xs text-[var(--arc-text-muted)]">{NOT_EARNED_YET}</p>;
  const ago = formatRelativeTime(achievement.earnedAt ?? '', USAGE_AGE);
  if (!ago || !achievement.earnedAt) return null;
  const what = achievement.tier ? `${TIER_NAMES[achievement.tier]} earned` : 'Earned';
  return (
    <p className="text-xs text-[var(--arc-text-muted)]">
      {what}{' '}
      <time dateTime={achievement.earnedAt} title={new Date(achievement.earnedAt).toLocaleString()}>{ago}</time>
    </p>
  );
}

function Ladder({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  const label = hasTiers(achievement) ? 'Tiers' : 'Goal';
  return (
    <div className="space-y-1.5">
      <h4 className={SECTION_LABEL}>{label}</h4>
      <ul aria-label={label} className="space-y-1">
        {ladder(achievement).map((rung) => (
          <li key={rung.label} className="flex items-center gap-2 rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-alt)] px-2.5 py-1.5 text-xs">
            <span className={cn('h-2.5 w-2.5 shrink-0 rounded-full', rung.reached ? TIER_DOT[rung.tier ?? 'gold'] : 'bg-[var(--arc-border)]')} aria-hidden="true" />
            <span className={cn('flex-1', PRIMARY_TEXT)}>{rung.label}</span>
            <span className="flex items-center gap-1 text-[var(--arc-text-secondary)]">
              {rung.reached ? <Check className="h-3 w-3" aria-hidden="true" /> : <Circle className="h-3 w-3" aria-hidden="true" />}
              {rung.reached ? 'earned' : 'to go'}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** How far the next step is, or, with none left, where it stands. */
function NextStep({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  const now = nowText(achievement);
  if (!hasNextStep(achievement)) {
    const top = hasTiers(achievement) ? TOP_REACHED : '';
    const text = [top, now].filter(Boolean).join(' · ');
    return text ? <p className="text-xs text-[var(--arc-text-secondary)]">{text}</p> : null;
  }
  return (
    <div className="space-y-1.5">
      <p className="flex justify-between gap-2 text-xs text-[var(--arc-text-secondary)]">
        <span>{nextTier(achievement) ? TO_NEXT_TIER : PROGRESS}</span>
        <span className={cn('font-mono', PRIMARY_TEXT)}>{now ?? `${percentOf(achievement.progress)}%`}</span>
      </p>
      <ProgressBar progress={achievement.progress} className="block !h-1.5 w-full" />
    </div>
  );
}

/** Everything about the selected badge. */
export const DetailPanel = forwardRef<HTMLElement, Readonly<{ achievement: GolemAchievement; className?: string }>>(
  function DetailPanel({ achievement, className }, ref) {
    return (
      <aside ref={ref} aria-label={`About ${achievement.title}`} className={cn(CARD, 'min-w-0 space-y-4 p-4', className)}>
        <div className="flex flex-col items-center gap-2 text-center">
          <BadgeArt achievement={achievement} size="lg" />
          <h3 className={cn('text-base font-bold', PRIMARY_TEXT)}>{achievement.title}</h3>
          <p className="text-xs text-[var(--arc-text-secondary)]">{achievement.description}</p>
          <StatusWords achievement={achievement} />
        </div>
        <Ladder achievement={achievement} />
        <NextStep achievement={achievement} />
        <EarnedLine achievement={achievement} />
      </aside>
    );
  },
);
