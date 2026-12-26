/**
 * What `gol stats --json` adds to the summary, put into words: the security
 * section and the reliability and time section. Both skins draw these, so the
 * wording is the same in both and follows the output of `gol stats`.
 */
import type { GolemCounts, GolemSecurity, GolemStatsDetail, GolemTarget, GolemWork } from '../api/client';
import { formatSeconds, timesLabel } from '../lib/golemStats';

export const SECURITY_TITLE = 'Security';
export const RELIABILITY_TITLE = 'Reliability and time';
export const NO_SCANS = 'No security scans saved yet. Run gol validate security.';
export const NONE_OPEN = 'none open';
export const NOTHING_OPEN = 'nothing open';
export const NO_SINGLE_FINDINGS = 'not available, the scans keep none: time to fix, oldest, new, fixed, packages';

/** How many entries of a list are shown, as `gol stats` does. */
const LIST_LENGTH = 5;
const SPARK_POINTS = 40;
const SEVERITIES: ReadonlyArray<keyof GolemCounts> = ['critical', 'high', 'medium', 'low', 'negligible', 'unknown'];
const WEEKDAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];
const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;
const DAY_SECONDS = DAY_MS / 1000;

/** A value per point of a small column chart, and what it says to a screen reader. */
export interface Spark {
  values: number[];
  label: string;
}

/** One stat: its name, what it is, and a chart when it has one. */
export interface Fact {
  label: string;
  value: string;
  spark?: Spark;
}

export interface ListRow {
  key: string;
  name: string;
  value: string;
}

/** A stat with a row for each thing; `empty` is shown when there is none. */
export interface StatList {
  title: string;
  empty: string;
  rows: ListRow[];
  /** How many entries are left out of `rows`. */
  more: number;
}

export interface StatSection {
  title: string;
  /** Said instead of everything else when there is nothing to show. */
  note?: string;
  facts: Fact[];
  lists: StatList[];
}

const sum = (values: number[]): number => values.reduce((total, n) => total + n, 0);
const totalOf = (counts: GolemCounts): number => sum(SEVERITIES.map((severity) => counts[severity]));
const percentOf = (share: number): number => Math.round(share * 100);
const plural = (count: number, one: string): string => `${count} ${one}${count === 1 ? '' : 's'}`;

/** "2 high, 1 medium", worst first. */
export function countsText(counts: GolemCounts): string {
  const parts = SEVERITIES.filter((severity) => counts[severity] > 0).map((severity) => `${counts[severity]} ${severity}`);
  return parts.length > 0 ? parts.join(', ') : NOTHING_OPEN;
}

/** A length of time in its largest unit, from minutes to days. */
export function ageText(ms: number): string {
  if (ms < HOUR_MS) return `${Math.floor(ms / MINUTE_MS)}m`;
  if (ms < DAY_MS) return `${Math.floor(ms / HOUR_MS)}h`;
  return `${Math.floor(ms / DAY_MS)}d`;
}

export function agoText(at: string, now: number): string {
  const ms = now - Date.parse(at);
  return ms < MINUTE_MS ? 'just now' : `${ageText(ms)} ago`;
}

function workLabel(work: GolemWork): string {
  return `${work.name} ${work.kind}`.trim();
}

function targetLabel(target: Pick<GolemTarget, 'kind' | 'name'>): string {
  return `${target.name} ${target.kind}`.trim();
}

function list(title: string, empty: string, rows: ListRow[]): StatList {
  return { title, empty, rows: rows.slice(0, LIST_LENGTH), more: Math.max(0, rows.length - LIST_LENGTH) };
}

function historyFact(history: GolemSecurity['history']): Fact {
  const label = 'Over scans';
  if (history.length < 2) return { label, value: 'needs two scans in the period' };
  const totals = history.slice(-SPARK_POINTS).map((point) => totalOf(point.counts));
  const value = `from ${totals[0]} to ${totals[totals.length - 1]} open in ${totals.length} scans`;
  return { label, value, spark: { values: totals, label: 'Open findings after each scan' } };
}

function fixableText(security: GolemSecurity): string {
  const open = totalOf(security.counts);
  if (open === 0) return NONE_OPEN;
  return `${security.fixable} of ${open} (${percentOf(security.fixable / open)}%)`;
}

function timeToFixText(timeToFix: GolemSecurity['timeToFix']): string {
  const parts = SEVERITIES.flatMap((severity) => {
    const fix = timeToFix[severity];
    return fix ? [`${severity} ${(fix.seconds / DAY_SECONDS).toFixed(1)} days (${fix.fixed} fixed)`] : [];
  });
  return parts.length > 0 ? `median ${parts.join(', ')}` : 'nothing was fixed in the period';
}

function oldestText(oldest: GolemSecurity['oldest'], now: number): string {
  const finding = oldest[0];
  if (!finding) return NONE_OPEN;
  const target = targetLabel({ kind: finding.kind, name: finding.target });
  return `${finding.id} ${finding.severity} ${finding.package} in ${target}, first seen ${agoText(finding.firstSeen, now)}`;
}

/** The stats that need single findings, which scans of detail `summary` do not keep. */
function findingFacts(security: GolemSecurity, now: number): Fact[] {
  if (security.detail === 'summary') return [{ label: 'Single findings', value: NO_SINGLE_FINDINGS }];
  return [
    { label: 'New and fixed', value: `${security.new} new, ${security.fixed} fixed in the period` },
    { label: 'Time to fix', value: timeToFixText(security.timeToFix) },
    { label: 'Oldest open', value: oldestText(security.oldest, now) },
  ];
}

function lastScanText(security: GolemSecurity, now: number): string {
  const { lastScan, db, scans } = security;
  if (!lastScan) return 'never';
  const database = db ? `database ${ageText(Date.parse(lastScan) - Date.parse(db))} old at that scan` : 'database age unknown';
  return `${agoText(lastScan, now)}, ${database}, ${plural(scans, 'scan')} in the period`;
}

function coverageText({ built, scanned, missing }: GolemSecurity['coverage']): string {
  if (built === 0) return 'not available, the runs of the period name no images';
  const value = `${scanned} of ${built} images built have a scan (${Math.floor((scanned / built) * 100)}%)`;
  if (missing.length === 0) return value;
  const named = missing.slice(0, LIST_LENGTH).map((image) => image.name).join(', ');
  const rest = missing.length > LIST_LENGTH ? ` and ${missing.length - LIST_LENGTH} more` : '';
  return `${value}, missing ${named}${rest}`;
}

function symbolsText({ withSymbols, latestTargets }: GolemSecurity): string {
  const share = latestTargets > 0 ? percentOf(withSymbols / latestTargets) : 0;
  return `${withSymbols} of ${latestTargets} targets (${share}%)`;
}

function securityLists(security: GolemSecurity): StatList[] {
  const vulnerable = list('Most vulnerable', NONE_OPEN, security.targets.map((target) => ({
    key: targetLabel(target),
    name: targetLabel(target),
    value: countsText(target.counts),
  })));
  const sizes = list('SBOM packages', 'the scans tell no number of packages', security.sizes.map((target) => ({
    key: targetLabel(target),
    name: targetLabel(target),
    value: `${target.latest}, first ${target.first}`,
  })));
  if (security.detail === 'summary') return [vulnerable, sizes];
  const packages = list('Worst packages', NONE_OPEN, security.packages.map((entry) => ({
    key: entry.package,
    name: entry.package,
    value: countsText(entry.counts),
  })));
  return [packages, vulnerable, sizes];
}

/** What the scans found; `now` is what the ages count from. */
export function securitySection(security: GolemSecurity, now: number = Date.now()): StatSection {
  if (!security.available) return { title: SECURITY_TITLE, note: NO_SCANS, facts: [], lists: [] };
  return {
    title: SECURITY_TITLE,
    facts: [
      { label: 'Open findings', value: countsText(security.counts) },
      historyFact(security.history),
      { label: 'Fixable', value: fixableText(security) },
      ...findingFacts(security, now),
      { label: 'Last scan', value: lastScanText(security, now) },
      { label: 'Scan coverage', value: coverageText(security.coverage) },
      { label: 'With symbols', value: symbolsText(security) },
    ],
    lists: securityLists(security),
  };
}

function flakyText({ flaky, flakyReruns }: GolemStatsDetail['reliability']): string {
  const times = sum(flaky.map((work) => work.times));
  const value = times > 0
    ? `failed, then passed on the same commit: ${timesLabel(times)}`
    : 'no failure was followed by a pass on the same commit';
  return flakyReruns > 0 ? `${value} · ${plural(flakyReruns, 'CI run')} passed on a rerun` : value;
}

function reliabilityFacts({ reliability, runs }: GolemStatsDetail): Fact[] {
  const { lostSeconds, recoveries, recoverySeconds, stopped, stoppedShare, stoppedSeconds } = reliability;
  return [
    { label: 'Flaky', value: flakyText(reliability) },
    { label: 'Time lost', value: lostSeconds > 0 ? `${formatSeconds(lostSeconds)} in failed runs` : 'none, no run failed' },
    {
      label: 'Recovery',
      value: recoveries > 0
        ? `typically ${formatSeconds(recoverySeconds)} from a failure to the next pass (${timesLabel(recoveries)})`
        : 'no failed run was followed by a pass',
    },
    {
      label: 'Stopped',
      value: stopped > 0
        ? `${stopped} of ${runs.runs} runs (${percentOf(stoppedShare)}%), typically after ${formatSeconds(stoppedSeconds)}`
        : 'no run was stopped',
    },
  ];
}

function typicalText({ command, now, before }: GolemStatsDetail['timing']['trend']): string {
  const current = now.typical > 0 ? `typical ${command} ${formatSeconds(now.typical)}` : `no passing ${command}`;
  return before.typical > 0 ? `${current} (was ${formatSeconds(before.typical)})` : current;
}

function trendText(trend: GolemStatsDetail['timing']['trend'], days: number): string {
  if (!trend.available) {
    return `not available, ${days === 0 ? 'all time has no period before it' : 'no runs in the period before'}`;
  }
  const passed = `${Math.floor(trend.now.passRate * 100)}% passed (was ${Math.floor(trend.before.passRate * 100)}%)`;
  return `${typicalText(trend)}, ${passed}, over ${days} days`;
}

function deploysText({ count, perWeek, gaps, gapSeconds }: GolemStatsDetail['timing']['deploys']): string {
  if (count === 0) return 'none in this period';
  const value = `${count}, ${perWeek.toFixed(1)} a week`;
  return gaps > 0 ? `${value}, typically ${formatSeconds(gapSeconds)} after a build` : value;
}

/** The index of the largest value, the first of equal ones. */
const peak = (values: number[]): number => values.indexOf(Math.max(...values));

function busiestFacts({ hours, weekdays }: GolemStatsDetail['timing']['busiest']): Fact[] {
  const hour = String(peak(hours)).padStart(2, '0');
  return [
    { label: 'Runs by hour', value: `0-23h, most at ${hour}:00`, spark: { values: hours, label: 'Runs by hour of day' } },
    { label: 'Runs by weekday', value: `Mon-Sun, most on ${WEEKDAYS[peak(weekdays)]}`, spark: { values: weekdays, label: 'Runs by weekday' } },
  ];
}

function timingLists({ stepShare, parallelism, byGol }: GolemStatsDetail['timing']): StatList[] {
  const atOnce = new Map(parallelism.map((step) => [step.step, step.atOnce]));
  // Every step and version is shown, as `gol stats` does.
  const steps = stepShare.map((step) => {
    const together = atOnce.get(step.step);
    const parallel = together ? ` · ${together.toFixed(1)} at once` : '';
    return { key: step.step, name: step.step, value: `${percentOf(step.share)}% · ${formatSeconds(step.seconds)}${parallel}` };
  });
  const versions = byGol.map((entry) => ({
    key: entry.version,
    name: entry.version,
    value: `${formatSeconds(entry.typical)} · ${plural(entry.runs, 'run')}`,
  }));
  return [
    { title: 'Step share', empty: 'no passing run has steps that took time', rows: steps, more: 0 },
    { title: 'By gol version', empty: 'no passing run tells its gol version', rows: versions, more: 0 },
  ];
}

/** How reliable the runs of the last `days` days were and where their time went. */
export function reliabilitySection(golem: GolemStatsDetail, days: number): StatSection {
  const { timing, reliability } = golem;
  const flaky = list('Flaky work', 'nothing was flaky', reliability.flaky.map((work) => ({
    key: workLabel(work),
    name: workLabel(work),
    value: timesLabel(work.times),
  })));
  return {
    title: RELIABILITY_TITLE,
    facts: [
      ...reliabilityFacts(golem),
      { label: 'Trend', value: trendText(timing.trend, days) },
      { label: 'Deploys', value: deploysText(timing.deploys) },
      ...busiestFacts(timing.busiest),
    ],
    lists: [flaky, ...timingLists(timing)],
  };
}

/** The sections to draw under the summary; none when arc summarised the runs itself. */
export function golemSections(golem: GolemStatsDetail | undefined, days: number, now: number = Date.now()): StatSection[] {
  if (!golem) return [];
  const security = securitySection(golem.security, now);
  return golem.runs.runs > 0 ? [security, reliabilitySection(golem, days)] : [security];
}
