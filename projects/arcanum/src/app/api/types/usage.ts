/** One thing the Stats view counts: a feature being used, or an error shown. */
export type UsageEvent =
  | { kind: 'feature'; name: string }
  | { kind: 'error'; source: string; message: string };

export interface UsageCounterRow {
  name: string;
  count: number;
  last: string;
}

export interface UsageErrorGroup {
  source: string;
  message: string;
  count: number;
  last: string;
}

export interface UsageCantripRow {
  name: string;
  runs: number;
  failed: number;
  medianMs: number;
  last: string;
}

/** Everything recorded about feature use, errors and cantrip runs on this machine. */
export interface UsageReport {
  since: string;
  features: UsageCounterRow[];
  errors: UsageErrorGroup[];
  cantrips: UsageCantripRow[];
  days: { date: string; count: number }[];
}
