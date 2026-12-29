// @vitest-environment node
import { describe, expect, it } from 'vitest';

import {
  detectCpuLimit,
  parseCgroupV1,
  parseCgroupV2,
  parseWorkerOverride,
  readTextOrNull,
  resolveMaxWorkers,
  resolveWorkerCap,
  describeWorkerPool,
  type ReadText,
} from './cpuQuota';

/** Builds a reader backed by a fixed path->contents map. */
function readerFor(files: Record<string, string>): ReadText {
  return (path) => files[path] ?? null;
}

const V2 = '/sys/fs/cgroup/cpu.max';
const V1_QUOTA = '/sys/fs/cgroup/cpu/cpu.cfs_quota_us';
const V1_PERIOD = '/sys/fs/cgroup/cpu/cpu.cfs_period_us';

describe('parseCgroupV2', () => {
  it.each([
    ['four whole CPUs', '400000 100000', 4],
    ['a fractional allowance', '150000 100000', 1.5],
    ['a non-default period', '200000 50000', 4],
    ['a trailing newline', '400000 100000\n', 4],
    ['an omitted period (defaults to 100000)', '250000', 2.5],
    ['the unlimited sentinel', 'max 100000', null],
    ['a zero quota', '0 100000', null],
    ['a zero period', '400000 0', null],
    ['unparseable text', 'not-a-number 100000', null],
    ['an empty payload', '', null],
    ['a missing file', null, null],
  ])('reads %s', (_label, text, expected) => {
    expect(parseCgroupV2(text as string | null)).toBe(expected);
  });
});

describe('parseCgroupV1', () => {
  it.each([
    ['a quota/period pair', '400000', '100000', 4],
    ['a fractional allowance', '50000', '100000', 0.5],
    ['the unlimited sentinel (-1)', '-1', '100000', null],
    ['a zero period', '400000', '0', null],
    ['a missing quota file', null, '100000', null],
    ['a missing period file', '400000', null, null],
    ['unparseable text', 'nope', '100000', null],
  ])('reads %s', (_label, quota, period, expected) => {
    expect(parseCgroupV1(quota as string | null, period as string | null)).toBe(
      expected,
    );
  });
});

describe('detectCpuLimit', () => {
  it('prefers cgroup v2 when both hierarchies are present', () => {
    const read = readerFor({
      [V2]: '400000 100000',
      [V1_QUOTA]: '800000',
      [V1_PERIOD]: '100000',
    });
    expect(detectCpuLimit(read)).toBe(4);
  });

  it('falls back to cgroup v1 when v2 is absent', () => {
    const read = readerFor({ [V1_QUOTA]: '200000', [V1_PERIOD]: '100000' });
    expect(detectCpuLimit(read)).toBe(2);
  });

  it('falls back to cgroup v1 when v2 reports unlimited', () => {
    const read = readerFor({
      [V2]: 'max 100000',
      [V1_QUOTA]: '300000',
      [V1_PERIOD]: '100000',
    });
    expect(detectCpuLimit(read)).toBe(3);
  });

  it('returns null when no quota is readable anywhere', () => {
    expect(detectCpuLimit(readerFor({}))).toBeNull();
  });

  it('defaults to the real filesystem reader without throwing', () => {
    // Exercises the production default on whatever host runs the suite: the
    // value is environment-dependent, but it must never throw and must be
    // either null or a positive allowance.
    const detected = detectCpuLimit();
    expect(detected === null || detected > 0).toBe(true);
  });
});

describe('readTextOrNull', () => {
  it('returns null for a path that does not exist', () => {
    expect(readTextOrNull('/definitely/not/a/real/cgroup/file')).toBeNull();
  });

  it('reads a file that does exist', () => {
    expect(readTextOrNull('package.json')).toContain('"name"');
  });
});

describe('resolveMaxWorkers', () => {
  it.each([
    ['caps a pod limited well below the node', 4, 64, 4],
    ['caps a modest pod', 2, 16, 2],
    ['floors a fractional allowance', 3.7, 16, 3],
    ['never returns less than one worker', 0.25, 16, 1],
    ['defers to vitest when quota equals host cores', 16, 16, null],
    ['defers to vitest when quota exceeds host cores', 32, 16, null],
    ['defers to vitest when no quota was detected', null, 16, null],
    ['defers to vitest when the host count is nonsense', 4, 0, null],
  ])('%s', (_label, limit, hostCpus, expected) => {
    expect(resolveMaxWorkers(limit as number | null, hostCpus as number)).toBe(
      expected,
    );
  });

  it('is a no-op on an unconstrained developer machine', () => {
    // The regression this guards: a change that made the cap unconditional
    // would silently serialise local runs. Quota >= cores must stay null.
    expect(resolveMaxWorkers(14, 14)).toBeNull();
  });

  it('corrects the Kubernetes oversubscription case it exists for', () => {
    // An ARC pod holding 4 CPUs on a 64-core node: vitest would otherwise size
    // its pool from 64 and thrash. This is the exact shape of the CI failure.
    expect(resolveMaxWorkers(4, 64)).toBe(4);
  });
});

describe('parseWorkerOverride', () => {
  it.each([
    ['a whole worker count', '4', 4],
    ['surrounding whitespace', '  6 \n', 6],
    ['a single worker', '1', 1],
    ['a fractional value (floored)', '3.9', 3],
    ['undefined (variable unset)', undefined, null],
    ['null', null, null],
    ['an empty string', '', null],
    ['whitespace only', '   ', null],
    ['zero', '0', null],
    ['a negative value', '-2', null],
    ['a sub-one fraction', '0.5', null],
    ['unparseable text', 'lots', null],
  ])('parses %s', (_label, raw, expected) => {
    expect(parseWorkerOverride(raw as string | null | undefined)).toBe(expected);
  });
});

describe('resolveWorkerCap', () => {
  it.each([
    ['an override wins over detection', 2, 4, 64, 2],
    ['an override wins even when unconstrained', 3, null, 8, 3],
    ['an override wins over a covering quota', 6, 16, 16, 6],
    ['falls back to detection when no override', null, 4, 64, 4],
    ['defers to vitest with no override and no quota', null, null, 16, null],
    ['defers to vitest when quota covers all cores', null, 16, 16, null],
  ])('%s', (_label, override, cpuLimit, hostCpus, expected) => {
    expect(
      resolveWorkerCap(
        override as number | null,
        cpuLimit as number | null,
        hostCpus as number,
      ),
    ).toBe(expected);
  });
});

describe('describeWorkerPool', () => {
  it.each<[string, number | null, number | null, number | null, number, string]>([
    [
      'names the override that capped the pool',
      4, 4, null, 64,
      'capping worker pool at 4 (VITEST_MAX_WORKERS=4)',
    ],
    [
      'names the cgroup quota that capped the pool',
      4, null, 4, 64,
      'capping worker pool at 4 (cgroup CPU quota 4 < 64 available cores)',
    ],
    [
      'calls out the misconfiguration when neither input is readable',
      null, null, null, 64,
      'worker pool uncapped: no VITEST_MAX_WORKERS and no readable cgroup CPU quota, sizing from 64 available cores',
    ],
    [
      'explains an uncapped pool that a covering quota justifies',
      null, null, 16, 16,
      'worker pool uncapped: cgroup CPU quota 16 covers all 16 available cores',
    ],
  ])('%s', (_label, cap, override, cpuLimit, hostCpus, expected) => {
    expect(describeWorkerPool(cap, override, cpuLimit, hostCpus)).toBe(expected);
  });

  /**
   * The silent case is the one that let CI run oversubscribed for weeks, so the
   * uncapped readings must never be empty or indistinguishable from a cap.
   */
  it('always says something, capped or not', () => {
    for (const cap of [4, null]) {
      expect(describeWorkerPool(cap, null, null, 64)).not.toBe('');
    }
  });
});
