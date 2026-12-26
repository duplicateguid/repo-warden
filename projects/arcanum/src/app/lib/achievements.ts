/** Where the Achievements destination lives and how other parts of the app link to it. */

/** Route of the destination, relative to the shell. */
export const ACHIEVEMENTS_PATH = 'achievements';
/** Query parameter naming the repository whose achievements are shown. */
export const REPO_PARAM = 'repo';
/** Query parameter with the window in days; 0 is all time. */
export const DAYS_PARAM = 'days';

/** The windows a golem stat can be asked for. */
export const GOLEM_WINDOWS = [
  { days: 7, label: '7d' },
  { days: 30, label: '30d' },
  { days: 0, label: 'All' },
] as const;
export const DEFAULT_GOLEM_DAYS = 30;

/** The link to the achievements of one repository over a window. */
export function achievementsHref(repoId: string, days: number = DEFAULT_GOLEM_DAYS): string {
  const params = new URLSearchParams({ [REPO_PARAM]: repoId, [DAYS_PARAM]: String(days) });
  return `/${ACHIEVEMENTS_PATH}?${params.toString()}`;
}

/** The window a `days` parameter names, or the default for anything else. */
export function parseDays(value: string | null): number {
  const days = Number(value);
  return value !== null && GOLEM_WINDOWS.some((option) => option.days === days) ? days : DEFAULT_GOLEM_DAYS;
}
