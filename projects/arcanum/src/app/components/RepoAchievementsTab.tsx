import { useState } from 'react';
import { useSearchParams } from 'react-router';
import { DAYS_PARAM, parseDays } from '../lib/achievements';
import { ACHIEVEMENTS_TITLE } from '../skins/golemParts';
import { AchievementsBody, PeriodPills } from '../views/achievementParts';
import { useAchievements } from '../views/useAchievements';

/**
 * Every golem achievement of the repository whose page this is, first over the
 * window the address names.
 */
export function RepoAchievementsTab({ repoId }: Readonly<{ repoId: string }>) {
  const [searchParams] = useSearchParams();
  const [days, setDays] = useState<number>(() => parseDays(searchParams.get(DAYS_PARAM)));
  const state = useAchievements(repoId, days);
  return (
    <section aria-label={ACHIEVEMENTS_TITLE} className="space-y-3 p-4">
      <div className="flex justify-end">
        <PeriodPills days={days} onSelect={setDays} />
      </div>
      <AchievementsBody state={state} days={days} compact />
    </section>
  );
}
