/**
 * Container-aware CPU detection for sizing the vitest worker pool.
 *
 * Node's `os.cpus()` reports the cores of the *host kernel*, not the CPU quota
 * the current cgroup is actually allowed to burn. Inside a Kubernetes pod — which
 * is how containerised CI runners execute — that means a pod
 * limited to a few CPUs still sees every core on the node, so vitest sizes its
 * pool from the wrong number and spawns far more workers than can ever run.
 *
 * The consequence is not lost throughput (the machine is the bottleneck either
 * way) but inflated *wall time per test*: every worker time-slices, so a test
 * needing 350ms of CPU can take many seconds of wall clock and trip a
 * wall-clock timeout while being entirely correct. Capping the pool at the real
 * quota removes that inflation without weakening a single assertion.
 *
 * Detection is deliberately fail-open: when no quota is readable, or the quota
 * is at least the host core count, these helpers return `null` and the caller
 * leaves vitest's own defaults untouched. For environments that detection
 * cannot see — a pod (or the golem build container it spawns) with a CPU
 * *request* but no hard *limit* — {@link parseWorkerOverride} provides a
 * deterministic `VITEST_MAX_WORKERS` escape hatch that {@link resolveWorkerCap}
 * applies ahead of automatic detection.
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
 * environment variable.
 *
 * This is the deterministic escape hatch for the environment cgroup detection
 * cannot see: an ARC pod (or the golem build container it spawns) that carries
 * a CPU *request* but no hard *limit* exposes no readable quota, so automatic
 * detection fail-opens and vitest sizes its pool from the whole node. An
 * operator can set this variable to size the pool directly.
 *
 * Absent, blank, non-numeric, or sub-1 values yield `null` so the caller falls
 * through to automatic detection; a valid value is floored to a whole worker
 * count.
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
 * The cap used to announce itself only when it *applied*, which made its most
 * dangerous outcome — not applying at all — completely silent. That is how a
 * `VITEST_MAX_WORKERS` that never reached the build container went unnoticed
 * while every suite ran oversubscribed against the whole node: the absence of a
 * log line looks identical to a healthy developer laptop.
 *
 * So the uncapped case is now stated out loud, and names which of the two
 * inputs was missing, because "no override and no quota" inside a container is
 * a misconfiguration while the same reading on a laptop is correct and
 * expected.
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
