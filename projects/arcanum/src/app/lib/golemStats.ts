const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;

/** Whole numbers and tenths only, with no trailing ".0". */
function trim(value: number): string {
  return String(Math.round(value * 10) / 10);
}

/**
 * A duration as golem prints it: tenths of a second under a minute ("21.6s"),
 * minutes and seconds under an hour ("6m 10s"), hours and minutes above.
 */
export function formatSeconds(seconds: number): string {
  if (seconds < SECONDS_PER_MINUTE) return `${trim(seconds)}s`;
  const totalMinutes = Math.floor(seconds / SECONDS_PER_MINUTE);
  const restSeconds = Math.round(seconds - totalMinutes * SECONDS_PER_MINUTE);
  if (totalMinutes < MINUTES_PER_HOUR) return `${totalMinutes}m ${restSeconds}s`;
  const hours = Math.floor(totalMinutes / MINUTES_PER_HOUR);
  return `${hours}h ${totalMinutes - hours * MINUTES_PER_HOUR}m`;
}

/** A bar's height as a percentage of the tallest, never below a visible sliver. */
export function barHeight(seconds: number, longest: number, floor = 8): number {
  if (longest <= 0) return floor;
  return Math.max(floor, Math.round((seconds / longest) * 100));
}

/** "last 7 days" or "all time", for the panel's caption. */
export function describeWindow(days: number): string {
  return days > 0 ? `last ${days} days` : 'all time';
}

/** "3 times", "1 time". */
export function timesLabel(count: number): string {
  return `${count} time${count === 1 ? '' : 's'}`;
}
