/** The top of the Trophy case: how much is earned, the latest and the closest. */
import { cn } from '@loom/utils';
import type { ReactNode } from 'react';
import type { GolemAchievement } from '../api/client';
import { almostThere, completion, nowText, percentOf, TIER_NAMES, tierCounts, type Completion } from '../lib/trophyCase';
import { formatRelativeTime, USAGE_AGE } from '../lib/relativeTime';
import { EARNED, ProgressBar, recentAchievements } from './golemParts';
import { BadgeArt, CARD, SECTION_LABEL, TIER_DOT } from './trophyParts';

const LATEST_TITLE = 'Latest';
const ALMOST_TITLE = 'Almost there';
const RING_RADIUS = 40;
const RING_LENGTH = 2 * Math.PI * RING_RADIUS;
const ROW_BUTTON = 'w-full rounded-md p-1 text-left text-xs hover:bg-[var(--arc-bg-hover)]';
const PRIMARY_NAME = 'min-w-0 flex-1 truncate font-semibold text-[var(--arc-text-primary)]';

function Ring({ done }: Readonly<{ done: Completion }>) {
  return (
    <svg viewBox="0 0 96 96" className="h-24 w-24 shrink-0" role="img" aria-label={`${done.earned} of ${done.total} ${EARNED}, ${done.percent}%`}>
      <circle cx="48" cy="48" r={RING_RADIUS} fill="none" stroke="var(--arc-bg-hover)" strokeWidth="10" />
      {done.percent > 0 && (
        <circle
          cx="48" cy="48" r={RING_RADIUS} fill="none" stroke="var(--arc-accent-gold)" strokeWidth="10"
          strokeDasharray={`${(done.percent / 100) * RING_LENGTH} ${RING_LENGTH}`}
          transform="rotate(-90 48 48)"
        />
      )}
      <text x="48" y="55" textAnchor="middle" fontSize="21" fontWeight="700" fill="var(--arc-text-primary)">{`${done.percent}%`}</text>
    </svg>
  );
}

function CompletionCard({ achievements }: Readonly<{ achievements: ReadonlyArray<GolemAchievement> }>) {
  const done = completion(achievements);
  const tiers = tierCounts(achievements);
  return (
    <div className={cn(CARD, 'flex items-center gap-4 p-4')}>
      <Ring done={done} />
      <div className="space-y-1.5">
        <p className="text-[var(--arc-text-muted)] text-xs">
          <span className="text-2xl font-bold text-[var(--arc-text-primary)]">{done.earned}</span> of {done.total} {EARNED}
        </p>
        {tiers.length > 0 && (
          <ul aria-label="Tiers held" className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-[var(--arc-text-secondary)]">
            {tiers.map(({ tier, count }) => (
              <li key={tier} className="flex items-center gap-1">
                <span className={cn('h-2 w-2 rounded-full', TIER_DOT[tier])} aria-hidden="true" />
                <span className="font-bold text-[var(--arc-text-primary)]">{count}</span> {TIER_NAMES[tier].toLowerCase()}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function ListCard({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className={cn(CARD, 'space-y-2 p-4')}>
      <h3 className={SECTION_LABEL}>{title}</h3>
      <ul className="space-y-1">{children}</ul>
    </section>
  );
}

interface HeroProps {
  achievements: ReadonlyArray<GolemAchievement>;
  onPick: (id: string) => void;
}

function LatestCard({ achievements, onPick }: Readonly<HeroProps>) {
  const latest = recentAchievements(achievements);
  if (latest.length === 0) return null;
  return (
    <ListCard title={LATEST_TITLE}>
      {latest.map((achievement) => (
        <li key={achievement.id}>
          <button type="button" onClick={() => onPick(achievement.id)} className={cn(ROW_BUTTON, 'flex items-center gap-2')}>
            <BadgeArt achievement={achievement} size="sm" />
            <span className={PRIMARY_NAME}>{achievement.title}</span>
            {achievement.tier && <span className="shrink-0 text-[var(--arc-text-secondary)]">{TIER_NAMES[achievement.tier]}</span>}
            <time dateTime={achievement.earnedAt} title={new Date(achievement.earnedAt).toLocaleString()} className="shrink-0 text-[var(--arc-text-muted)]">
              {formatRelativeTime(achievement.earnedAt, USAGE_AGE)}
            </time>
          </button>
        </li>
      ))}
    </ListCard>
  );
}

function AlmostCard({ achievements, onPick }: Readonly<HeroProps>) {
  const almost = almostThere(achievements);
  if (almost.length === 0) return null;
  return (
    <ListCard title={ALMOST_TITLE}>
      {almost.map((achievement) => (
        <li key={achievement.id}>
          <button type="button" onClick={() => onPick(achievement.id)} className={cn(ROW_BUTTON, 'space-y-1')}>
            <span className="flex items-baseline gap-2">
              <span className={PRIMARY_NAME}>{achievement.title}</span>
              <span className="shrink-0 font-mono text-[var(--arc-text-secondary)]">{nowText(achievement) ?? `${percentOf(achievement.progress)}%`}</span>
            </span>
            <ProgressBar progress={achievement.progress} className="block w-full" />
          </button>
        </li>
      ))}
    </ListCard>
  );
}

export function TrophyHero({ achievements, onPick }: Readonly<HeroProps>) {
  return (
    <div className="grid grid-cols-[repeat(auto-fit,minmax(min(16rem,100%),1fr))] gap-3">
      <CompletionCard achievements={achievements} />
      <LatestCard achievements={achievements} onPick={onPick} />
      <AlmostCard achievements={achievements} onPick={onPick} />
    </div>
  );
}
