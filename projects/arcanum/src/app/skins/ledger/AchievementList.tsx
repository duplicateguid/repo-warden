import type { GolemAchievement } from '../../api/client';
import type { AchievementListProps } from '../../views/useAchievements';
import { AchievementMark, achievementGroups, achievementState, ProgressBar } from '../golemParts';

const LABEL = 'text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium';

function AchievementRow({ achievement }: Readonly<{ achievement: GolemAchievement }>) {
  const tone = achievement.earned ? 'text-[var(--arc-accent-gold)]' : 'text-[var(--arc-text-tertiary)]';
  const { status, hasProgress, detail } = achievementState(achievement);
  return (
    <li className="flex items-center gap-2 text-xs">
      <AchievementMark achievement={achievement} className={achievement.icon ? 'h-6 w-6 shrink-0' : 'h-3.5 w-3.5 shrink-0'} starClassName={tone} />
      <span className="shrink-0 font-semibold text-[var(--arc-text-primary)]">{achievement.title}</span>
      <span className="min-w-0 flex-1 truncate text-[var(--arc-text-tertiary)]">{achievement.description}</span>
      {status && <span className="shrink-0 text-[var(--arc-accent-gold)]">{status}</span>}
      {hasProgress && <ProgressBar progress={achievement.progress} className="w-16 shrink-0" />}
      {detail && <span className="shrink-0 font-mono text-[var(--arc-text-secondary)]">{detail}</span>}
    </li>
  );
}

/**
 * The achievements as one row each: badge, name, what it takes, the tier
 * reached and the progress, grouped when golem worked them out. Every skin
 * draws this until one registers its own `achievementList`.
 */
export function AchievementList({ achievements }: Readonly<AchievementListProps>) {
  return (
    <div className="space-y-3">
      {achievementGroups(achievements).map((group) => (
        <div key={group.id}>
          {group.title && <h3 className={LABEL}>{group.title}</h3>}
          <ul className="mt-1 space-y-1.5" aria-label={group.title}>
            {group.achievements.map((achievement) => (
              <AchievementRow key={achievement.id} achievement={achievement} />
            ))}
          </ul>
        </div>
      ))}
    </div>
  );
}
