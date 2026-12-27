import { useMemo } from 'react';
import { useSearchParams } from 'react-router';
import { ChoicePills } from '../components/ChoicePills';
import { DAYS_PARAM, parseDays, REPO_PARAM } from '../lib/achievements';
import { useTopbar } from '../shell/ShellContext';
import { ACHIEVEMENTS_TITLE, MUTED_NOTE } from '../skins/golemParts';
import { AchievementsBody, PeriodPills } from './achievementParts';
import { useAchievements } from './useAchievements';

const REPO_LABEL = 'Repository';
const NO_GOLEM_REPOS = 'No tracked repository is built with golem.';

/** What the view needs to know of a tracked repository. */
export interface AchievementsRepo {
  id: string;
  name: string;
  hasGolem: boolean;
}

/** The repository and window in the URL, so that the stats boards can link to them. */
function useSelection(repos: ReadonlyArray<AchievementsRepo>) {
  const [params, setParams] = useSearchParams();
  const asked = params.get(REPO_PARAM);
  const repo = repos.find((candidate) => candidate.id === asked) ?? repos[0] ?? null;
  const set = (name: string, value: string) => {
    const next = new URLSearchParams(params);
    next.set(name, value);
    setParams(next, { replace: true });
  };
  return {
    repo,
    days: parseDays(params.get(DAYS_PARAM)),
    selectRepo: (id: string) => set(REPO_PARAM, id),
    selectDays: (days: number) => set(DAYS_PARAM, String(days)),
  };
}

/**
 * Achievements destination: every golem achievement of one tracked repository.
 * This is the shell: it chooses the repository and the window, `useAchievements`
 * gets the data and the active skin's `achievementList` draws it.
 */
export function AchievementsView({ repos }: Readonly<{ repos: ReadonlyArray<AchievementsRepo> }>) {
  const golemRepos = useMemo(() => repos.filter((repo) => repo.hasGolem), [repos]);
  const { repo, days, selectRepo, selectDays } = useSelection(golemRepos);
  const state = useAchievements(repo?.id ?? null, days);
  useTopbar(useMemo(() => ({ subtitle: repo?.name, showSearch: false }), [repo?.name]));

  if (!repo) return <p className={`p-4 ${MUTED_NOTE}`}>{NO_GOLEM_REPOS}</p>;
  return (
    <section aria-label={ACHIEVEMENTS_TITLE} className="space-y-3 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <ChoicePills
          label={REPO_LABEL}
          choices={golemRepos.map((candidate) => ({ value: candidate.id, label: candidate.name }))}
          selected={repo.id}
          onSelect={selectRepo}
        />
        <span className="flex-1" />
        <PeriodPills days={days} onSelect={selectDays} />
      </div>
      <AchievementsBody state={state} days={days} />
    </section>
  );
}
