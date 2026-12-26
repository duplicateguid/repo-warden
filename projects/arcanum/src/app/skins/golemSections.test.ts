import { describe, expect, it } from 'vitest';
import type { GolemAchievement, GolemSecurity, GolemStatsDetail } from '../api/client';
import { GOLEM, GOLEM_ACHIEVEMENTS } from './golemFixture';
import {
  ageText,
  agoText,
  countsText,
  golemSections,
  NO_SCANS,
  NO_SINGLE_FINDINGS,
  reliabilitySection,
  securitySection,
  type StatSection,
} from './golemSections';
import { achievementGroups, achievementState, moreText } from './golemParts';

const NOW = Date.parse('2026-03-01T12:00:00Z');
const NONE = { critical: 0, high: 0, medium: 0, low: 0, negligible: 0, unknown: 0 };

const value = (section: StatSection, label: string) => section.facts.find((fact) => fact.label === label)?.value;
const list = (section: StatSection, title: string) => section.lists.find((entry) => entry.title === title)!;
const security = (overrides: Partial<GolemSecurity> = {}) => securitySection({ ...GOLEM.security, ...overrides }, NOW);
const golem = (overrides: Partial<GolemStatsDetail> = {}): GolemStatsDetail => ({ ...GOLEM, ...overrides });

describe('golem section wording', () => {
  it.each([
    [NONE, 'nothing open'],
    [{ ...NONE, critical: 1, low: 2 }, '1 critical, 2 low'],
  ])('counts findings by severity', (counts, text) => {
    expect(countsText(counts)).toBe(text);
  });

  it.each([
    [90_000, '1m'],
    [7_200_000, '2h'],
    [172_800_000, '2d'],
  ])('writes an age in its largest unit', (ms, text) => {
    expect(ageText(ms)).toBe(text);
  });

  it('says just now for under a minute', () => {
    expect(agoText('2026-03-01T11:59:30Z', NOW)).toBe('just now');
  });

  it('draws every security stat', () => {
    const section = security();
    expect(section.note).toBeUndefined();
    expect(value(section, 'Open findings')).toBe('2 high, 1 medium, 1 low');
    expect(value(section, 'Over scans')).toBe('from 3 to 4 open in 3 scans');
    expect(value(section, 'Fixable')).toBe('2 of 4 (50%)');
    expect(value(section, 'New and fixed')).toBe('2 new, 1 fixed in the period');
    expect(value(section, 'Time to fix')).toBe('median critical 10.0 days (1 fixed)');
    expect(value(section, 'Oldest open')).toBe('CVE-2026-3 medium openssl in web image, first seen 19d ago');
    expect(value(section, 'Last scan')).toBe('2d ago, database 1d old at that scan, 3 scans in the period');
    expect(value(section, 'Scan coverage')).toBe('1 of 2 images built have a scan (50%), missing api');
    expect(section.lists.map((entry) => entry.title)).toEqual(['Worst packages', 'Most vulnerable', 'SBOM packages']);
    expect(list(section, 'Most vulnerable').rows[0]).toMatchObject({ name: 'web image', value: '1 high, 1 medium, 1 low' });
  });

  it('leaves out what needs single findings when the scans keep none', () => {
    const section = security({ detail: 'summary' });
    expect(value(section, 'Single findings')).toBe(NO_SINGLE_FINDINGS);
    for (const label of ['New and fixed', 'Time to fix', 'Oldest open']) expect(value(section, label)).toBeUndefined();
    expect(section.lists.map((entry) => entry.title)).toEqual(['Most vulnerable', 'SBOM packages']);
  });

  it('says there are no scans', () => {
    expect(security({ available: false })).toEqual({ title: 'Security', note: NO_SCANS, facts: [], lists: [] });
  });

  it('words a history with nothing in it', () => {
    const section = security({
      counts: NONE, history: [], oldest: [], targets: [], packages: [], sizes: [], timeToFix: {},
      lastScan: null, db: null, latestTargets: 0, withSymbols: 0,
      coverage: { built: 0, scanned: 0, missing: [] },
    });
    expect(value(section, 'Over scans')).toBe('needs two scans in the period');
    expect(value(section, 'Fixable')).toBe('none open');
    expect(value(section, 'Time to fix')).toBe('nothing was fixed in the period');
    expect(value(section, 'Oldest open')).toBe('none open');
    expect(value(section, 'Last scan')).toBe('never');
    expect(value(section, 'Scan coverage')).toBe('not available, the runs of the period name no images');
    expect(value(section, 'With symbols')).toBe('0 of 0 targets (0%)');
  });

  it('says when the database age is unknown', () => {
    expect(value(security({ db: null, scans: 1 }), 'Last scan')).toBe('2d ago, database age unknown, 1 scan in the period');
  });

  it('cuts long lists and counts the rest', () => {
    const missing = Array.from({ length: 7 }, (_, i) => ({ repo: 'r', name: `img${i}` }));
    const packages = missing.map((image) => ({ package: image.name, counts: NONE }));
    const section = security({ packages, coverage: { built: 7, scanned: 0, missing } });
    expect(list(section, 'Worst packages')).toMatchObject({ more: 2 });
    expect(list(section, 'Worst packages').rows).toHaveLength(5);
    expect(value(section, 'Scan coverage')).toContain('and 2 more');
    expect(value(security({ coverage: { built: 1, scanned: 1, missing: [] } }), 'Scan coverage')).toBe('1 of 1 images built have a scan (100%)');
    expect(moreText(2)).toBe('and 2 more');
  });

  it('draws every reliability and time stat', () => {
    const section = reliabilitySection(GOLEM, 30);
    expect(value(section, 'Flaky')).toBe('failed, then passed on the same commit: 1 time');
    expect(value(section, 'Time lost')).toBe('52s in failed runs');
    expect(value(section, 'Recovery')).toBe('typically 1h 0m from a failure to the next pass (1 time)');
    expect(value(section, 'Stopped')).toBe('1 of 12 runs (8%), typically after 12s');
    expect(value(section, 'Trend')).toBe('typical build 1m 28s (was 1m 48s), 90% passed (was 100%), over 30 days');
    expect(value(section, 'Deploys')).toBe('1, 0.2 a week, typically 47h 58m after a build');
    expect(value(section, 'Runs by hour')).toBe('0-23h, most at 12:00');
    expect(value(section, 'Runs by weekday')).toBe('Mon-Sun, most on Wednesday');
    expect(list(section, 'Flaky work').rows).toEqual([{ key: 'web image', name: 'web image', value: '1 time' }]);
    expect(list(section, 'Step share').rows[1]).toMatchObject({ name: 'Build container images', value: '52% · 46s · 1.7 at once' });
    expect(list(section, 'By gol version').rows[0]).toMatchObject({ name: '1.16.0', value: '1m 38s · 1 run' });
  });

  it('words reliability with nothing behind it', () => {
    const quiet = golem({
      reliability: { flaky: [], flakyReruns: 2, lostSeconds: 0, recoveries: 0, recoverySeconds: 0, stopped: 0, stoppedSeconds: 0, stoppedShare: 0 },
      timing: { ...GOLEM.timing, deploys: { count: 0, perWeek: 0, gaps: 0, gapSeconds: 0 } },
    });
    const section = reliabilitySection(quiet, 30);
    expect(value(section, 'Flaky')).toBe('no failure was followed by a pass on the same commit · 2 CI runs passed on a rerun');
    expect(value(section, 'Time lost')).toBe('none, no run failed');
    expect(value(section, 'Recovery')).toBe('no failed run was followed by a pass');
    expect(value(section, 'Stopped')).toBe('no run was stopped');
    expect(value(section, 'Deploys')).toBe('none in this period');
  });

  it.each([
    [0, 'not available, all time has no period before it'],
    [7, 'not available, no runs in the period before'],
  ])('says why there is no trend over %i days', (days, text) => {
    const timing = { ...GOLEM.timing, trend: { ...GOLEM.timing.trend, available: false } };
    expect(value(reliabilitySection(golem({ timing }), days), 'Trend')).toBe(text);
  });

  it('words a trend and deploys without typical times or gaps', () => {
    const { trend } = GOLEM.timing;
    const timing = {
      ...GOLEM.timing,
      trend: { ...trend, now: { ...trend.now, typical: 0 }, before: { ...trend.before, typical: 0 } },
      deploys: { count: 2, perWeek: 1, gaps: 0, gapSeconds: 0 },
    };
    const section = reliabilitySection(golem({ timing }), 7);
    expect(value(section, 'Trend')).toBe('no passing build, 90% passed (was 100%), over 7 days');
    expect(value(section, 'Deploys')).toBe('2, 1.0 a week');
  });

  it('draws no sections without golem, and no run section without runs', () => {
    expect(golemSections(undefined, 30)).toEqual([]);
    expect(golemSections(GOLEM, 30).map((section) => section.title)).toEqual(['Security', 'Reliability and time']);
    const scansOnly = golem({ runs: { ...GOLEM.runs, runs: 0 } });
    expect(golemSections(scansOnly, 30).map((section) => section.title)).toEqual(['Security']);
  });
});

describe('golem achievements', () => {
  it('groups those golem worked out', () => {
    expect(achievementGroups(GOLEM_ACHIEVEMENTS).map((group) => [group.title, group.achievements.length])).toEqual([['Runs', 2], ['Security', 1]]);
    expect(achievementGroups(GOLEM_ACHIEVEMENTS.slice(0, 2)).map((group) => group.title)).toEqual(['Runs']);
  });

  it('keeps one of a group it does not know, last', () => {
    const newer = { ...GOLEM_ACHIEVEMENTS[1], id: 'new', group: 'speed' } as unknown as GolemAchievement;
    const groups = achievementGroups([newer, ...GOLEM_ACHIEVEMENTS]);
    expect(groups.map((group) => [group.title, group.achievements.length])).toEqual([['Runs', 2], ['Security', 1], ['Other', 1]]);
  });

  it('leaves the others in one unnamed list', () => {
    const plain = [{ id: 'a', title: 'A', description: 'a', earned: false, progress: 0 }];
    expect(achievementGroups(plain)).toEqual([{ id: 'all', achievements: plain }]);
  });

  it.each([
    ['an earned tier with more to reach', GOLEM_ACHIEVEMENTS[0], { status: 'earned · bronze', hasProgress: true, detail: 'best 10' }],
    ['a finished one', GOLEM_ACHIEVEMENTS[1], { status: 'earned', hasProgress: false, detail: undefined }],
    ['an unearned one', GOLEM_ACHIEVEMENTS[2], { status: '', hasProgress: true, detail: '10%' }],
    ['an earned one without golem', { id: 'q', title: 'Q', description: 'q', earned: true, progress: 1, detail: 'x' }, { status: 'earned', hasProgress: false, detail: undefined }],
  ])('says the state of %s', (_, achievement, state) => {
    expect(achievementState(achievement)).toEqual(state);
  });
});
