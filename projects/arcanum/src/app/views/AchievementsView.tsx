import { useMemo } from 'react';
import { useSearchParams } from 'react-router';
import { DAYS_PARAM, GOLEM_WINDOWS, parseDays, REPO_PARAM } from '../lib/achievements';
import { toolbarToggle } from '../lib/controls';
import { describeWindow } from '../lib/golemStats';
import { useTopbar } from '../shell/ShellContext';
import { earnedText, MUTED_NOTE } from '../skins/golemParts';
import { SkinSlot } from '../skins/SkinSlot';
import { useAchievements, type AchievementsState } from './useAchievements';

const REPO_LABEL = 'Repository';
const WINDOW_LABEL = 'Period';
const NO_GOLEM_REPOS = 'No tracked repository is built with golem.';
const NOTHING_SAVED = 'Golem has not saved any runs or security scans for this repository on this machine.';
const OWN_NOTE = "worked out by Arcanum, since golem's stats plugin did not answer";
const RETRY = 'Try again';
const PILL = '!h-7 !gap-1.5 !px-2.5 !text-[11px]';
const LOADING = <p className={MUTED_NOTE}>Loading…</p>;

/** What the view needs to know of a tracked repository. */
export interface AchievementsRepo {
  id: string;
  name: string;
  hasGolem: boolean;
}

interface Choice<T> {
  value: T;
  label: string;
}

interface ChoicePillsProps<T> {
  label: string;
  choices: ReadonlyArray<Choice<T>>;
  selected: T | null;
  onSelect: (value: T) => void;
}

function ChoicePills<T extends string | number>({ label, choices, selected, onSelect }: Readonly<ChoicePillsProps<T>>) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap items-center gap-1">
      {choices.map((choice) => (
        <button
          key={choice.value}
          type="button"
          aria-pressed={choice.value === selected}
          onClick={() => onSelect(choice.value)}
          className={`${toolbarToggle(choice.value === selected)} ${PILL}`}
        >
          {choice.label}
        </button>
      ))}
    </div>
  );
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

function Body({ state, days }: Readonly<{ state: AchievementsState; days: number }>) {
  const { achievements, available, fromGolem, loading, error, reload } = state;
  if (loading) return LOADING;
  if (error) {
    return (
      <p className={MUTED_NOTE}>
        {error}{' '}
        <button type="button" onClick={reload} className="underline hover:text-[var(--arc-text-primary)]">{RETRY}</button>
      </p>
    );
  }
  if (!available) return <p className={MUTED_NOTE}>{NOTHING_SAVED}</p>;
  const source = fromGolem ? '' : ` · ${OWN_NOTE}`;
  return (
    <>
      <p className={MUTED_NOTE}>{`${earnedText(achievements)} · ${describeWindow(days)}${source}`}</p>
      <SkinSlot name="achievementList" fallback={LOADING} achievements={achievements} />
    </>
  );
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
    <section aria-label="Achievements" className="space-y-3 p-4">
      <div className="flex flex-wrap items-center gap-3">
        <ChoicePills
          label={REPO_LABEL}
          choices={golemRepos.map((candidate) => ({ value: candidate.id, label: candidate.name }))}
          selected={repo.id}
          onSelect={selectRepo}
        />
        <span className="flex-1" />
        <ChoicePills
          label={WINDOW_LABEL}
          choices={GOLEM_WINDOWS.map((option) => ({ value: option.days, label: option.label }))}
          selected={days}
          onSelect={selectDays}
        />
      </div>
      <Body state={state} days={days} />
    </section>
  );
}
