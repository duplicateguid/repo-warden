import { cn } from '@loom/utils';
import { useEffect, useRef, useState } from 'react';
import type { GolemAchievement } from '../../api/client';
import { ChoicePills } from '../../components/ChoicePills';
import {
  completion, filterAchievements, filterCounts, inProgress, nextTier, nowText, percentOf, TIER_NAMES,
  TROPHY_FILTERS, badgeStatus, type TrophyFilter,
} from '../../lib/trophyCase';
import type { AchievementListProps } from '../../views/useAchievements';
import { achievementGroups, EARNED, ProgressBar, type AchievementGroup } from '../golemParts';
import { TrophyHero } from '../trophyHero';
import { BadgeArt, BadgeGrid, DetailPanel, SECTION_LABEL } from '../trophyParts';

const FILTER_LABEL = 'Show';
const NO_MATCH = 'No achievements match this filter.';
const ALL_LABEL = 'Achievements';
const EARNED_TITLE = 'Earned';
const IN_PROGRESS_TITLE = 'In progress';
const NOT_STARTED = 'not started';
const NOT_STARTED_TITLE = 'Not started';
const NOTHING_EARNED = 'Nothing earned yet.';
const SPLIT = 'flex flex-wrap items-start gap-4';
const MAIN_COLUMN = 'min-w-0 flex-[999_1_28rem] space-y-4';
/** Beside the badges when there is room, below them when not. */
const DETAIL_COLUMN = 'sticky top-2 flex-[1_1_17rem]';

interface CaseProps {
  achievements: ReadonlyArray<GolemAchievement>;
  selected: string | null;
  onSelect: (id: string | null) => void;
}

/**
 * Brings the detail into view after a badge is picked: it may be below the
 * badges, out of sight.
 */
function useRevealedDetail(onSelect: CaseProps['onSelect']) {
  const panel = useRef<HTMLElement>(null);
  const [picks, setPicks] = useState(0);
  useEffect(() => {
    if (picks > 0) panel.current?.scrollIntoView?.({ block: 'nearest' });
  }, [picks]);
  const pick = (id: string | null) => {
    onSelect(id);
    setPicks((count) => count + 1);
  };
  return { panel, pick };
}

function GroupSection({ group, shown, selectedId, onPick }: Readonly<{ group: AchievementGroup; shown: ReadonlyArray<GolemAchievement>; selectedId: string | null; onPick: (id: string) => void }>) {
  const { earned, total } = completion(group.achievements);
  const title = group.title ?? ALL_LABEL;
  return (
    <section aria-label={title} className="space-y-2">
      <div className="flex items-baseline gap-2">
        <h3 className="text-sm font-semibold text-[var(--arc-text-primary)]">{title}</h3>
        <span className="text-xs text-[var(--arc-text-muted)]">{`${earned} of ${total} ${EARNED}`}</span>
      </div>
      <BadgeGrid label={title} achievements={shown} selectedId={selectedId} onPick={onPick} />
    </section>
  );
}

/** The destination's arrangement: hero, filters, a grid per group and the detail. */
function FullCase({ achievements, selected, onSelect }: Readonly<CaseProps>) {
  const [filter, setFilter] = useState<TrophyFilter>('all');
  const { panel, pick } = useRevealedDetail(onSelect);
  const groups = achievementGroups(achievements);
  const current = achievements.find((a) => a.id === selected) ?? groups[0]?.achievements[0];
  const counts = filterCounts(achievements);
  const visible = groups
    .map((group) => ({ group, shown: filterAchievements(group.achievements, filter) }))
    .filter(({ shown }) => shown.length > 0);
  return (
    <div className="space-y-4">
      <TrophyHero achievements={achievements} onPick={pick} />
      <ChoicePills
        label={FILTER_LABEL}
        choices={TROPHY_FILTERS.map(({ value, label }) => ({ value, label: `${label} ${counts[value]}` }))}
        selected={filter}
        onSelect={setFilter}
      />
      <div className={SPLIT}>
        <div className={MAIN_COLUMN}>
          {visible.length === 0 && <p className="text-xs text-[var(--arc-text-muted)]">{NO_MATCH}</p>}
          {visible.map(({ group, shown }) => (
            <GroupSection key={group.id} group={group} shown={shown} selectedId={current?.id ?? null} onPick={pick} />
          ))}
        </div>
        {current && <DetailPanel ref={panel} achievement={current} className={DETAIL_COLUMN} />}
      </div>
    </div>
  );
}

function ProgressRow({ achievement, selected, onPick }: Readonly<{ achievement: GolemAchievement; selected: boolean; onPick: (id: string) => void }>) {
  const next = nextTier(achievement);
  return (
    <li className="border-t border-[var(--arc-border)]">
      <button
        type="button"
        aria-pressed={selected}
        onClick={() => onPick(achievement.id)}
        className={cn('flex w-full flex-wrap items-center gap-3 px-2 py-2 text-left text-xs hover:bg-[var(--arc-bg-hover)]', selected && 'bg-[var(--arc-bg-hover)] ring-2 ring-inset ring-[var(--arc-accent-cyan)]')}
      >
        <BadgeArt achievement={achievement} size="sm" />
        <span className="min-w-0 flex-[1_1_12rem]">
          <span className="block font-semibold text-[var(--arc-text-primary)]">{[achievement.title, next && TIER_NAMES[next]].filter(Boolean).join(' · ')}</span>
          <span className="block text-[var(--arc-text-muted)]">{achievement.description}</span>
        </span>
        <ProgressBar progress={achievement.progress} className="block flex-[1_1_8rem]" />
        <span className="ml-auto min-w-20 text-right font-mono text-[var(--arc-text-secondary)]">{nowText(achievement) ?? `${percentOf(achievement.progress)}%`}</span>
      </button>
    </li>
  );
}

function NotStarted({ achievements, selectedId, onPick }: Readonly<{ achievements: ReadonlyArray<GolemAchievement>; selectedId: string | null; onPick: (id: string) => void }>) {
  const [open, setOpen] = useState(false);
  if (achievements.length === 0) return null;
  return (
    <div className="space-y-2">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] px-3 py-1.5 text-xs text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)]"
      >
        {`${open ? 'Hide' : 'Show'} ${achievements.length} ${NOT_STARTED}`}
      </button>
      {open && <BadgeGrid label={NOT_STARTED_TITLE} achievements={achievements} selectedId={selectedId} onPick={onPick} />}
    </div>
  );
}

/**
 * A repository tab's arrangement: how much is earned, the earned badges, a row
 * for each on its way and the rest behind a button. The detail shows once a
 * badge is picked; picking it again puts it away.
 */
function CompactCase({ achievements, selected, onSelect }: Readonly<CaseProps>) {
  const { panel, pick } = useRevealedDetail(onSelect);
  const toggle = (id: string) => pick(id === selected ? null : id);
  const current = achievements.find((a) => a.id === selected);
  const selectedId = current?.id ?? null;
  const done = completion(achievements);
  const earned = achievements.filter((a) => a.earned);
  const started = inProgress(achievements);
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <p className="text-xs text-[var(--arc-text-muted)]">
          <span className="text-2xl font-bold text-[var(--arc-text-primary)]">{done.earned}</span>
          {` of ${done.total} ${EARNED} in this repository`}
        </p>
        <span className="block h-2 overflow-hidden rounded-full bg-[var(--arc-bg-hover)]" aria-hidden="true">
          <span className="block h-full bg-[var(--arc-accent-gold)]" style={{ width: `${done.percent}%` }} />
        </span>
      </div>
      <div className={SPLIT}>
        <div className={MAIN_COLUMN}>
          {earned.length > 0 ? (
            <section aria-label={EARNED_TITLE} className="space-y-2">
              <h3 className={SECTION_LABEL}>{EARNED_TITLE}</h3>
              <BadgeGrid label={EARNED_TITLE} achievements={earned} selectedId={selectedId} onPick={toggle} />
            </section>
          ) : (
            <p className="text-xs text-[var(--arc-text-muted)]">{NOTHING_EARNED}</p>
          )}
          {started.length > 0 && (
            <section aria-label={IN_PROGRESS_TITLE} className="space-y-2">
              <h3 className={SECTION_LABEL}>{IN_PROGRESS_TITLE}</h3>
              <ul>
                {started.map((achievement) => (
                  <ProgressRow key={achievement.id} achievement={achievement} selected={achievement.id === selectedId} onPick={toggle} />
                ))}
              </ul>
            </section>
          )}
          <NotStarted achievements={achievements.filter((a) => badgeStatus(a) === 'locked')} selectedId={selectedId} onPick={toggle} />
        </div>
        {current && <DetailPanel ref={panel} achievement={current} className={DETAIL_COLUMN} />}
      </div>
    </div>
  );
}

/**
 * The achievements as a trophy case of badges. Every skin draws this until one
 * registers its own `achievementList`.
 */
export function TrophyCase({ compact, ...props }: Readonly<AchievementListProps>) {
  return compact ? <CompactCase {...props} /> : <FullCase {...props} />;
}
