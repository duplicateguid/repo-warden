export type { UsageCantripRow, UsageCounterRow, UsageErrorGroup, UsageReport } from '../generated/usage';

/** One thing the Stats view counts: a feature being used, or an error shown. */
export type UsageEvent =
  | { kind: 'feature'; name: string }
  | { kind: 'error'; source: string; message: string };
