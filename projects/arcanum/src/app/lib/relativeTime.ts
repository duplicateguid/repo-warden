const MS_PER_SECOND = 1000;
const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;
const HOURS_PER_DAY = 24;
const DAYS_PER_WEEK = 7;
const DAYS_PER_MONTH = 30;

const AGO = ' ago';

export interface RelativeTimeOptions {
  /** What follows the amount. Defaults to " ago". */
  suffix?: string;
  /** Says "just now" under a minute and for future times. When false these read "0m ago" and "-5m ago". Defaults to true. */
  justNow?: boolean;
  /** Rounds to the nearest second before choosing a unit, so 59.5s reads "1m ago". Defaults to rounding down. */
  nearestSecond?: boolean;
  /** The word for one day ago, in place of "1d ago". */
  yesterday?: string;
  /** How old times read: days without limit (the default), weeks from 7 days, months from 30 days, or a date such as "Jun 1" from 7 days. */
  older?: 'days' | 'weeks' | 'months' | 'date';
  /** The text for an unreadable timestamp. Without it the result contains "NaN" or "Invalid Date". */
  invalid?: string;
}

/** When a repository was last refreshed: "2w ago" from a week on. */
export const REFRESH_AGE: RelativeTimeOptions = { older: 'weeks' };

/** A pull request's age: "0m ago" when new, "2mo ago" from 30 days on. */
export const PR_AGE: RelativeTimeOptions = { justNow: false, older: 'months' };

/** A pull request's age in lists, without the "ago". */
export const PR_AGE_SHORT: RelativeTimeOptions = { ...PR_AGE, suffix: '' };

/** When a feature was last used or an achievement earned: empty for an unreadable time. */
export const USAGE_AGE: RelativeTimeOptions = { nearestSecond: true, yesterday: 'yesterday', invalid: '' };

/** When a notification arrived: a date from a week on. */
export const NOTIFICATION_AGE: RelativeTimeOptions = { yesterday: 'Yesterday', older: 'date' };

/** The limits are negated so that an unreadable time (NaN days) takes the oldest form, as it always has. */
function formatDays(days: number, then: Date, older: RelativeTimeOptions['older'], suffix: string): string {
  if (older === 'weeks' && !(days < DAYS_PER_WEEK)) return `${Math.floor(days / DAYS_PER_WEEK)}w${suffix}`;
  if (older === 'months' && !(days < DAYS_PER_MONTH)) return `${Math.floor(days / DAYS_PER_MONTH)}mo${suffix}`;
  if (older === 'date' && !(days < DAYS_PER_WEEK)) return then.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
  return `${days}d${suffix}`;
}

/** How long ago a timestamp was: "just now", "12m ago", "2h ago", "5d ago". */
export function formatRelativeTime(timestamp: string, options: Readonly<RelativeTimeOptions> = {}): string {
  const { suffix = AGO, justNow = true, nearestSecond = false, yesterday, older, invalid } = options;
  const then = new Date(timestamp);
  const elapsed = (Date.now() - then.getTime()) / MS_PER_SECOND;
  if (invalid !== undefined && Number.isNaN(elapsed)) return invalid;

  const seconds = nearestSecond ? Math.round(elapsed) : Math.floor(elapsed);
  const minutes = Math.floor(seconds / SECONDS_PER_MINUTE);
  if (justNow && minutes < 1) return 'just now';
  if (minutes < MINUTES_PER_HOUR) return `${minutes}m${suffix}`;

  const hours = Math.floor(minutes / MINUTES_PER_HOUR);
  if (hours < HOURS_PER_DAY) return `${hours}h${suffix}`;

  const days = Math.floor(hours / HOURS_PER_DAY);
  if (yesterday !== undefined && days === 1) return yesterday;
  return formatDays(days, then, older, suffix);
}
