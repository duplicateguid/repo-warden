import { defineConfig } from 'vitest/config';
import os from 'node:os';
import path from 'node:path';
import react from '@vitejs/plugin-react';

import { detectCpuLimit, describeWorkerPool, parseWorkerOverride, resolveWorkerCap } from './src/app/lib/cpuQuota';

// CI runs this suite inside a Kubernetes pod,
// where `os.availableParallelism()` reports the *node's* cores rather than the
// pod's CPU quota. Left uncorrected, vitest sizes its pool from that inflated
// number and every worker time-slices, inflating wall time per test until
// correct tests trip wall-clock timeouts. Capping the pool at the real quota
// removes the inflation without touching a single assertion, threshold, or
// timeout.
//
// Precedence: an explicit `VITEST_MAX_WORKERS` override wins, then automatic
// cgroup detection. The override is the deterministic knob for the case cgroup
// detection cannot see — a pod (or the golem build container it spawns) that
// carries a CPU *request* but no hard *limit*, where no quota is readable and
// the pool would otherwise be sized from the whole node.
//
// `resolveWorkerCap` returns null whenever there is no override and no quota is
// readable (or the quota already covers every visible core), so this is a no-op
// on developer machines and only takes effect where the pool was genuinely
// oversubscribed.
//
// `os.availableParallelism()` is preferred over `os.cpus().length` because on
// Linux it honours the process CPU-affinity mask, so a cpuset-limited pod is
// sized correctly without any further configuration.
const cpuLimit = detectCpuLimit();
const hostCpus = os.availableParallelism();
const workerOverride = parseWorkerOverride(process.env.VITEST_MAX_WORKERS);
const maxWorkers = resolveWorkerCap(workerOverride, cpuLimit, hostCpus);

// Always printed, capped or not. Announcing only the capped case made the
// failure mode silent: `VITEST_MAX_WORKERS` was set on the CI job but never
// forwarded into the golem build container, so no override and no cgroup quota
// were readable, vitest sized its pool from the whole Kubernetes node, and the
// only evidence was a log line that did not appear. An uncapped pool inside CI
// is now as loud as a capped one.
console.info(`[vitest] ${describeWorkerPool(maxWorkers, workerOverride, cpuLimit, hostCpus)}`);

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./vitest.setup.ts'],
    ...(maxWorkers === null ? {} : { maxWorkers, minWorkers: 1 }),
    // Suppress React's noisy "not wrapped in act(...)" warnings, which are test
    // infrastructure noise rather than actionable failures. Everything else
    // (real console errors/warnings, per-file results) is left untouched.
    onConsoleLog(log) {
      if (log.includes('act(...)') && log.includes('wrapped')) {
        return false;
      }
    },
    include: [
      'src/**/*.{test,spec}.{ts,tsx}',
      'packages/*/src/**/*.{test,spec}.{ts,tsx}',
    ],
    css: false,
    coverage: {
      provider: 'v8',
      // Emit lcov (consumed by Sonar via sonar.javascript.lcov.reportPaths) in
      // addition to a human-readable text summary. `task build-arcanum` copies
      // coverage/lcov.info into the artifacts tree for the CI Sonar scan.
      reporter: ['text', 'lcov'],
      // Report coverage across all analysed frontend sources, including the app
      // shell and workspace packages, so the Sonar quality gate reflects the
      // whole TS/React tree.
      include: ['src/**/*.{ts,tsx}', 'packages/*/src/**/*.{ts,tsx}'],
      exclude: [
        'src/**/*.{test,spec}.{ts,tsx}',
        'src/**/*.d.ts',
        'packages/*/src/**/*.{test,spec}.{ts,tsx}',
        'packages/*/src/**/*.d.ts',
      ],
    },
  },
});
