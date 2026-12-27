import { useState } from 'react';
import { DEFAULT_GOLEM_DAYS } from '../lib/achievements';
import { ACHIEVEMENTS_TITLE } from '../skins/golemParts';
import { AchievementsBody, PeriodPills } from '../views/achievementParts';
import { useAchievements } from '../views/useAchievements';

/** Every golem achievement of the repository whose page this is. */
export function RepoAchievementsTab({ repoId }: Readonly<{ repoId: string }>) {
  const [days, setDays] = useState<number>(DEFAULT_GOLEM_DAYS);
  const state = useAchievements(repoId, days);
  return (
    <section aria-label={ACHIEVEMENTS_TITLE} className="space-y-3 p-4">
      <div className="flex justify-end">
        <PeriodPills days={days} onSelect={setDays} />
      </div>
      <AchievementsBody state={state} days={days} />
    </section>
  );
}
