/**
 * Container-aware CPU detection for sizing the vitest worker pool.
 *
 * `os.cpus()` reports the cores of the host, not the CPU quota of the cgroup. In a
 * Kubernetes pod vitest would start far more workers than can run at once, and
 * correct tests would then exceed their time limits.
 *
 * When no quota is readable, or it covers every core, these helpers return `null`
 * and vitest's defaults stay. A pod with a CPU *request* but no *limit* has no
 * readable quota: `VITEST_MAX_WORKERS` ({@link parseWorkerOverride}) is for that,
 * and {@link resolveWorkerCap} applies it first.
 */
import { readFileSync } from 'node:fs';

const CGROUP_V2_MAX = '/sys/fs/cgroup/cpu.max';
const CGROUP_V1_QUOTA = '/sys/fs/cgroup/cpu/cpu.cfs_quota_us';
const CGROUP_V1_PERIOD = '/sys/fs/cgroup/cpu/cpu.cfs_period_us';

/** Reads a file, yielding `null` rather than throwing when it is absent. */
export type ReadText = (path: string) => string | null;

export const readTextOrNull: ReadText = (path) => {
  try {
    return readFileSync(path, 'utf8');
  } catch {
    return null;
  }
};

/** Divides a CFS quota by its period, rejecting the "unlimited" encodings. */
function quotient(quota: number, period: number): number | null {
  if (!Number.isFinite(quota) || !Number.isFinite(period)) return null;
  if (quota <= 0 || period <= 0) return null;
  return quota / period;
}

/** Parses a cgroup v2 `cpu.max` payload: `"<quota> <period>"` or `"max <period>"`. */
export function parseCgroupV2(text: string | null): number | null {
  if (!text) return null;
  const [rawQuota, rawPeriod = '100000'] = text.trim().split(/\s+/);
  if (rawQuota === 'max') return null;
  return quotient(Number(rawQuota), Number(rawPeriod));
}

/** Parses a cgroup v1 quota/period pair; a quota of `-1` means unlimited. */
export function parseCgroupV1(
  quotaText: string | null,
  periodText: string | null,
): number | null {
  if (!quotaText || !periodText) return null;
  return quotient(Number(quotaText.trim()), Number(periodText.trim()));
}

/** Returns the cgroup CPU allowance, preferring v2 and falling back to v1. */
export function detectCpuLimit(readText: ReadText = readTextOrNull): number | null {
  return (
    parseCgroupV2(readText(CGROUP_V2_MAX)) ??
    parseCgroupV1(readText(CGROUP_V1_QUOTA), readText(CGROUP_V1_PERIOD))
  );
}

/**
 * Resolves the worker cap, or `null` to mean "leave vitest's default alone".
 *
 * Returning `null` when the quota already meets or exceeds the visible core
 * count keeps this a no-op on unconstrained machines (developer laptops), so the
 * only environment whose behaviour changes is one that was genuinely
 * oversubscribed.
 */
export function resolveMaxWorkers(
  cpuLimit: number | null,
  hostCpus: number,
): number | null {
  if (cpuLimit === null || !Number.isFinite(cpuLimit)) return null;
  if (!Number.isFinite(hostCpus) || hostCpus < 1) return null;
  const usable = Math.max(1, Math.floor(cpuLimit));
  return usable >= hostCpus ? null : usable;
}

/**
 * Parses an explicit worker-count override such as the `VITEST_MAX_WORKERS`
 * environment variable, for where no quota can be read (see the top of this file).
 *
 * Absent, blank, non-numeric, or sub-1 values yield `null` so the caller falls
 * through to automatic detection; a valid value is floored to a whole worker count.
 */
export function parseWorkerOverride(
  raw: string | null | undefined,
): number | null {
  if (raw === null || raw === undefined) return null;
  const trimmed = raw.trim();
  if (trimmed === '') return null;
  const value = Number(trimmed);
  if (!Number.isFinite(value) || value < 1) return null;
  return Math.floor(value);
}

/**
 * Resolves the final vitest worker cap, applying an explicit override ahead of
 * automatic cgroup/affinity detection.
 *
 * An override always wins — even on an unconstrained machine — because an
 * operator that set it meant it. With no override, this defers to
 * {@link resolveMaxWorkers}, preserving the developer-laptop no-op. Returns
 * `null` to mean "leave vitest's default untouched".
 */
export function resolveWorkerCap(
  override: number | null,
  cpuLimit: number | null,
  hostCpus: number,
): number | null {
  if (override !== null) return override;
  return resolveMaxWorkers(cpuLimit, hostCpus);
}

/**
 * Describes the resolved worker pool for the CI log.
 *
 * The uncapped case is stated too, with the input that was missing: on a laptop it
 * is right, but in a container it means that `VITEST_MAX_WORKERS` did not arrive,
 * and nothing else would show it.
 */
export function describeWorkerPool(
  cap: number | null,
  override: number | null,
  cpuLimit: number | null,
  hostCpus: number,
): string {
  if (cap !== null) {
    const reason =
      override === null
        ? `cgroup CPU quota ${cpuLimit} < ${hostCpus} available cores`
        : `VITEST_MAX_WORKERS=${override}`;
    return `capping worker pool at ${cap} (${reason})`;
  }
  if (cpuLimit === null) {
    return `worker pool uncapped: no VITEST_MAX_WORKERS and no readable cgroup CPU quota, sizing from ${hostCpus} available cores`;
  }
  return `worker pool uncapped: cgroup CPU quota ${cpuLimit} covers all ${hostCpus} available cores`;
}
